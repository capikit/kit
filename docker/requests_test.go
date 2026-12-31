package docker

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/capikit/kit/netguard"
)

// daemon answers as Docker does and keeps what it was asked.
func daemon(t *testing.T, answers map[string]string) (*Client, *[]string, string) {
	t.Helper()
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		asked = append(asked, strings.TrimSpace(r.Method+" "+r.URL.RequestURI()+" "+string(body)))
		answer, ok := answers[r.Method+" "+r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			io.WriteString(w, `{"message":"no such thing"}`)
			return
		}
		io.WriteString(w, answer)
	}))
	t.Cleanup(srv.Close)
	c, err := New(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return c, &asked, srv.URL
}

func TestLists(t *testing.T) {
	ctx := context.Background()
	c, asked, _ := daemon(t, map[string]string{
		"GET /images/json": `[{"Id":"old","RepoTags":null,"Size":1048576,"Created":1},{"Id":"new","RepoTags":["web:2"],"Size":1572864,"Created":2}]`,
		"GET /networks":    `[{"Id":"2","Name":"shop","Driver":"bridge","Labels":{"a":"b"}},{"Id":"1","Name":"bridge","Driver":"bridge"}]`,
		"GET /volumes":     `{"Volumes":[{"Name":"z","Driver":"local"},{"Name":"data","Driver":"local","Labels":{"a":"b"}}]}`,
		"GET /info":        `{"Name":"box","NCPU":4,"ServerVersion":"29"}`,
	})
	images, err := c.ListImages(ctx)
	if err != nil || len(images) != 2 || images[0].ID != "new" || images[0].SizeMB != 1.5 || images[1].Tags == nil {
		t.Errorf("images, the newest first: %+v %v", images, err)
	}
	nets, err := c.ListNetworks(ctx, map[string]string{"a": "b"})
	if err != nil || len(nets) != 2 || nets[0].Name != "bridge" || nets[0].Labels == nil {
		t.Errorf("networks by name: %+v %v", nets, err)
	}
	vols, err := c.ListVolumes(ctx, nil)
	if err != nil || len(vols) != 2 || vols[0].Name != "data" || vols[1].Labels == nil {
		t.Errorf("volumes by name: %+v %v", vols, err)
	}
	if info, err := c.Info(ctx); err != nil || info.NCPU != 4 {
		t.Errorf("info: %+v %v", info, err)
	}
	if !strings.Contains((*asked)[1], "filters=%7B%22label%22%3A%5B%22a%3Db%22%5D%7D") {
		t.Errorf("the labels did not reach the daemon: %s", (*asked)[1])
	}
}

func TestImages(t *testing.T) {
	ctx := context.Background()
	c, asked, _ := daemon(t, map[string]string{
		"GET /images/web:2/json": `{"Config":{"ExposedPorts":{"80/tcp":{}}}}`,
		"POST /images/create":    `{"status":"Pulling"}` + "\n" + `{"status":"Done"}`,
		"DELETE /images/web:2":   `[]`,
	})
	if ok, err := c.ImageExists(ctx, "web:2"); !ok || err != nil {
		t.Errorf("one that is there: %v %v", ok, err)
	}
	if ok, err := c.ImageExists(ctx, "web:9"); ok || err != nil {
		t.Errorf("one that is not there: %v %v", ok, err)
	}
	if ports, err := c.ImagePorts(ctx, "web:2"); err != nil || len(ports) != 1 {
		t.Errorf("ports: %v %v", ports, err)
	}
	if err := c.PullImage(ctx, "registry.example.com:5000/web", map[string]string{"username": "ana"}); err != nil {
		t.Error(err)
	}
	if err := c.RemoveImage(ctx, "web:2", true); err != nil {
		t.Error(err)
	}
	for _, want := range []string{"POST /images/create?fromImage=registry.example.com%3A5000%2Fweb&tag=latest", "DELETE /images/web:2?force=1"} {
		if !slices.Contains(*asked, want) {
			t.Errorf("%q was not asked: %q", want, *asked)
		}
	}

	// An error comes in the middle of an answer that began well.
	c, _, _ = daemon(t, map[string]string{"POST /images/create": `{"status":"Pulling"}` + "\n" + `{"error":"manifest unknown"}`})
	if err := c.PullImage(ctx, "web:3", nil); err == nil || !strings.Contains(err.Error(), "manifest unknown") {
		t.Errorf("a pull that failed: %v", err)
	}
	c, _, _ = daemon(t, nil)
	if err := c.PullImage(ctx, "web:3", nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("a pull that was refused: %v", err)
	}
}

func TestContainerActions(t *testing.T) {
	ctx := context.Background()
	c, asked, _ := daemon(t, map[string]string{
		"POST /containers/web/restart":   "",
		"POST /containers/web/kill":      "",
		"POST /containers/web/pause":     "",
		"POST /containers/web/unpause":   "",
		"POST /containers/web/update":    "{}",
		"POST /networks/shop/connect":    "",
		"POST /networks/shop/disconnect": "",
		"GET /containers/web/stats":      `{"cpu_stats":{"cpu_usage":{"total_usage":7}},"memory_stats":{"usage":100,"stats":{"inactive_file":40}}}`,
	})
	for what, err := range map[string]error{
		"restart":    c.RestartContainer(ctx, "web", 5*time.Second),
		"kill":       c.KillContainer(ctx, "web", "SIGHUP"),
		"pause":      c.PauseContainer(ctx, "web"),
		"unpause":    c.UnpauseContainer(ctx, "web"),
		"limits":     c.UpdateLimits(ctx, "web", 64, 0.5),
		"connect":    c.ConnectNetwork(ctx, "shop", "web", []string{"site"}),
		"disconnect": c.DisconnectNetwork(ctx, "shop", "web"),
	} {
		if err != nil {
			t.Errorf("%s: %v", what, err)
		}
	}
	for _, want := range []string{
		"POST /containers/web/restart?t=5",
		"POST /containers/web/kill?signal=SIGHUP",
		`POST /containers/web/update {"Memory":67108864,"MemorySwap":67108864,"NanoCpus":500000000}`,
		`POST /networks/shop/connect {"Container":"web","EndpointConfig":{"Aliases":["site"]}}`,
	} {
		if !slices.Contains(*asked, want) {
			t.Errorf("%q was not asked: %q", want, *asked)
		}
	}
	// The cache of files that can be given back is not memory in use.
	if s, err := c.ContainerStats(ctx, "web"); err != nil || s != (Stats{CPUNanos: 7, Memory: 60}) {
		t.Errorf("stats: %+v %v", s, err)
	}
	if err := c.KillContainer(ctx, "other", "SIGHUP"); !errors.Is(err, ErrNotFound) || !strings.Contains(err.Error(), "no such thing") {
		t.Errorf("one that does not exist: %v", err)
	}
}

// An address that a person chose does not lead to this server.
func TestGuarded(t *testing.T) {
	ctx := context.Background()
	plain, asked, address := daemon(t, map[string]string{"GET /version": `{"Version":"29"}`})
	if plain.Host() != address {
		t.Errorf("host %q", plain.Host())
	}
	c, err := NewGuarded(address)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Version(ctx); !netguard.IsBlocked(err) || len(*asked) != 0 {
		t.Errorf("a daemon of this server was reached: %v %q", err, *asked)
	}
	if v, err := plain.Version(ctx); err != nil || v.Version != "29" {
		t.Errorf("the one of the settings: %+v %v", v, err)
	}
	for _, bad := range []string{"ssh://host", "::"} {
		if _, err := New(bad); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
}

func TestMarshalSpec(t *testing.T) {
	a, b := ContainerSpec{Image: "web:1"}, ContainerSpec{Image: "web:2"}
	if MarshalSpec(a) == MarshalSpec(b) || MarshalSpec(a) != MarshalSpec(ContainerSpec{Image: "web:1"}) {
		t.Error("two different specs look the same, or two equal ones do not")
	}
}

// said is one piece of what Docker sends of a container without a terminal: 1
// is what it wrote, 2 its errors.
func said(where byte, text string) string {
	return string([]byte{where, 0, 0, 0, 0, 0, 0, byte(len(text))}) + text
}

func TestReadContainers(t *testing.T) {
	ctx := context.Background()
	c, _, _ := daemon(t, map[string]string{
		"GET /containers/json": `[{"Id":"2","Names":["/web"],"State":"running","Ports":[
			{"IP":"0.0.0.0","PrivatePort":80,"PublicPort":8080,"Type":"tcp"},{"IP":"::","PrivatePort":80,"PublicPort":8080,"Type":"tcp"},{"PrivatePort":443,"Type":"tcp"}]},
			{"Id":"1","Names":["/db"],"State":"exited"}]`,
		"GET /containers/web/json": `{"Id":"2","Name":"/web","Image":"sha256:1","Config":{"Image":"web:2"},"State":{"Status":"running","Running":true,"Health":{"Status":"healthy"}},
			"NetworkSettings":{"Networks":{"shop":{"IPAddress":"10.1.0.2"}}}}`,
		"GET /containers/web/logs": said(1, "one\n") + said(2, "bad\n") + said(1, "two\n"),
		"GET /containers/tty/json": `{"Config":{"Tty":true}}`,
		"GET /containers/tty/logs": "as it is\n",
	})
	list, err := c.ListContainers(ctx, true, nil)
	if err != nil || len(list) != 2 || list[0].Name != "db" || list[0].Labels == nil {
		t.Fatalf("by name: %+v %v", list, err)
	}
	if p := list[1].Ports; len(p) != 1 || p[0].HostPort != 8080 {
		t.Errorf("a port open on both kinds of address is one: %+v", p)
	}
	d, err := c.InspectContainer(ctx, "web")
	if err != nil || d.Name != "web" || d.Image != "web:2" || d.Health != "healthy" || d.IP != "10.1.0.2" || !d.Running {
		t.Errorf("inspect: %+v %v", d, err)
	}
	if out, bad, err := c.Logs(ctx, "web", 10, time.Unix(5, 0)); err != nil || out != "one\ntwo\n" || bad != "bad\n" {
		t.Errorf("logs: %q %q %v", out, bad, err)
	}
	if out, _, err := c.Logs(ctx, "tty", 0, time.Time{}); err != nil || out != "as it is\n" {
		t.Errorf("logs of a terminal: %q %v", out, err)
	}
}

func TestRunCommands(t *testing.T) {
	ctx := context.Background()
	answers := map[string]string{
		"POST /containers/web/exec":   `{"Id":"e1"}`,
		"POST /exec/e1/start":         said(1, "hi"),
		"GET /exec/e1/json":           `{"ExitCode":4}`,
		"POST /containers/create":     `{"Id":"job"}`,
		"PUT /containers/job/archive": "",
		"POST /containers/job/start":  "",
		"POST /containers/job/wait":   `{"StatusCode":3}`,
		"GET /containers/job/logs":    said(2, "no room"),
		"GET /containers/job/json":    `{}`,
		"DELETE /containers/job":      "",
	}
	c, asked, _ := daemon(t, answers)
	res, err := c.Exec(ctx, "web", []string{"echo", "hi"}, "/", "", map[string]string{"A": "b"})
	if err != nil || res != (ExecResult{Stdout: "hi", ExitCode: 4}) {
		t.Errorf("exec: %+v %v", res, err)
	}
	job := ContainerSpec{Image: "web:2", NetworkNone: true}
	res, err = c.RunOnce(ctx, job, map[string][]byte{"in.txt": []byte("x")})
	if err != nil || res != (ExecResult{Stderr: "no room", ExitCode: 3}) {
		t.Errorf("run once: %+v %v", res, err)
	}
	const removed = "DELETE /containers/job?force=1&v=1"
	if last := (*asked)[len(*asked)-1]; last != removed {
		t.Errorf("the container stayed: %q", last)
	}

	// One that does not start is removed too.
	delete(answers, "POST /containers/job/start")
	if _, err := c.RunOnce(ctx, job, nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("a job that did not start: %v", err)
	}
	if last := (*asked)[len(*asked)-1]; last != removed {
		t.Errorf("the container that failed stayed: %q", last)
	}
	answers["POST /containers/job/wait"] = `{"StatusCode":1,"Error":{"Message":"lost"}}`
	if _, err := c.WaitContainer(ctx, "job"); err == nil || err.Error() != "lost" {
		t.Errorf("a wait that failed: %v", err)
	}
}

func TestMakeOnlyWhatIsMissing(t *testing.T) {
	ctx := context.Background()
	c, asked, _ := daemon(t, map[string]string{
		"GET /networks/there": "{}", "GET /volumes/there": "{}",
		"POST /networks/create": "{}", "POST /volumes/create": "{}",
		"DELETE /networks/there": "", "DELETE /volumes/there": "",
		"POST /containers/web/stop": "",
	})
	for name, isNew := range map[string]bool{"there": false, "missing": true} {
		if made, err := c.EnsureNetwork(ctx, name, nil, true); err != nil || made != isNew {
			t.Errorf("network %s: made %v, %v", name, made, err)
		}
		if made, err := c.EnsureVolume(ctx, name, nil); err != nil || made != isNew {
			t.Errorf("volume %s: made %v, %v", name, made, err)
		}
	}
	if err := errors.Join(c.RemoveNetwork(ctx, "there"), c.RemoveVolume(ctx, "there", true),
		c.StopContainer(ctx, "web", 3*time.Second), c.StopContainer(ctx, "web", -1)); err != nil {
		t.Error(err)
	}
	// Without a time, the container's own is the one that counts.
	if got := (*asked)[len(*asked)-2:]; got[0] != "POST /containers/web/stop?t=3" || got[1] != "POST /containers/web/stop" {
		t.Errorf("stops: %q", got)
	}
}

func TestCreateContainerLimits(t *testing.T) {
	c, asked, _ := daemon(t, map[string]string{"POST /containers/create": `{"Id":"c1"}`})
	if _, err := c.CreateContainer(context.Background(), ContainerSpec{Name: "web", Image: "web:2", Cmd: []string{"serve"}, Entrypoint: []string{"/bin/sh"},
		Env: map[string]string{"B": "2", "A": "1"}, Ports: []Port{{HostPort: 8080, ContainerPort: 80}},
		Mounts: []Mount{{Source: "/srv", Target: "/srv", ReadOnly: true}, {Source: "data", Target: "/data"}}, RestartPolicy: "always",
		MemoryMB: 64, CPUs: 0.5, StopSignal: "SIGINT", StopTimeout: 9, Network: "shop", Aliases: []string{"site"}}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"/containers/create?name=web", `"Env":["A=1","B=2"]`, `"80/tcp":[{"HostIp":"","HostPort":"8080"}]`,
		`"ReadOnly":true,"Source":"/srv","Target":"/srv","Type":"bind"`, `"Source":"data","Target":"/data","Type":"volume"`, `"Name":"always"`,
		`"Memory":67108864`, `"NanoCpus":500000000`, `"StopSignal":"SIGINT"`, `"StopTimeout":9`, `"NetworkMode":"shop"`, `"Aliases":["site"]`} {
		if !strings.Contains((*asked)[0], want) {
			t.Errorf("%s did not reach the daemon: %s", want, (*asked)[0])
		}
	}
}
