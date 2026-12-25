package pgtest_test

import (
	"bufio"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	holderVariable  = "PGTEST_HOLD_CONTAINER"
	serverVariable  = "MEET_FLOW_TEST_POSTGRES_DSN"
	holderReadyLine = "holding "
	removalPatience = 40 * time.Second
	removalPoll     = 250 * time.Millisecond

	containerNamePrefix = "meet-flow-pgtest-"
	startPatience       = 90 * time.Second
)

type holder struct {
	command *exec.Cmd
	dsn     string
}

func TestHoldsContainerForParentProcess(t *testing.T) {
	if os.Getenv(holderVariable) == "" {
		t.Skip("runs only as a child process of the container lifecycle tests")
	}
	fmt.Println(holderReadyLine + os.Getenv(serverVariable))
	time.Sleep(startPatience)
}

func holderEnvironment(extra ...string) []string {
	environment := slices.DeleteFunc(os.Environ(), func(entry string) bool {
		return strings.HasPrefix(entry, serverVariable+"=")
	})
	environment = append(environment, holderVariable+"=1", "RYUK_RECONNECTION_TIMEOUT=1s")
	return append(environment, extra...)
}

func holderArguments() []string {
	return []string{"-test.run=^TestHoldsContainerForParentProcess$", "-test.v", "-test.timeout=2m"}
}

func directHolder(t *testing.T, extra ...string) *exec.Cmd {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatalf("find test binary: %v", err)
	}
	command := exec.Command(executable, holderArguments()...)
	command.Env = holderEnvironment(extra...)
	return command
}

func holderInItsOwnRun(t *testing.T) *exec.Cmd {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatalf("find test binary: %v", err)
	}
	arguments := append([]string{"-c", `"$0" "$@"; :`, executable}, holderArguments()...)
	command := exec.Command("sh", arguments...)
	command.Env = holderEnvironment()
	return command
}

func startHolder(t *testing.T, command *exec.Cmd) *holder {
	t.Helper()
	if testing.Short() {
		t.Skip("needs Docker")
	}
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	command.Stderr = os.Stderr
	output, err := command.StdoutPipe()
	if err != nil {
		t.Fatalf("read holder output: %v", err)
	}
	if err := command.Start(); err != nil {
		t.Fatalf("start holder: %v", err)
	}
	started := &holder{command: command}
	t.Cleanup(started.kill)

	ready := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(output)
		for scanner.Scan() {
			if dsn, found := strings.CutPrefix(scanner.Text(), holderReadyLine); found {
				ready <- dsn
			}
		}
	}()
	select {
	case started.dsn = <-ready:
	case <-time.After(startPatience):
		t.Fatal("the holder never reported its database server")
	}
	return started
}

func (h *holder) kill() {
	_ = syscall.Kill(-h.command.Process.Pid, syscall.SIGKILL)
	_ = h.command.Wait()
}

func (h *holder) port(t *testing.T) string {
	t.Helper()
	parsed, err := url.Parse(h.dsn)
	if err != nil {
		t.Fatalf("parse holder connection string: %v", err)
	}
	return parsed.Port()
}

func containersPublishing(t *testing.T, port string) []string {
	t.Helper()
	output, err := exec.Command("docker", "ps", "-q", "--filter", "publish="+port).Output()
	if err != nil {
		t.Fatalf("list containers: %v", err)
	}
	return strings.Fields(string(output))
}

func sessionOf(t *testing.T, running *holder) string {
	t.Helper()
	name, err := exec.Command("docker", "ps", "--filter", "publish="+running.port(t), "--format", "{{.Names}}").Output()
	if err != nil {
		t.Fatalf("name the container: %v", err)
	}
	return strings.TrimPrefix(strings.TrimSpace(string(name)), containerNamePrefix)
}

func endRun(t *testing.T, session string, holders ...*holder) {
	t.Helper()
	for _, running := range holders {
		running.kill()
	}
	deadline := time.Now().Add(removalPatience)
	for {
		left, err := exec.Command("docker", "ps", "--all", "--quiet", "--filter", "name="+session).Output()
		if err == nil && len(left) == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("containers of the run still exist after %s: %s, error %v", removalPatience, left, err)
		}
		time.Sleep(removalPoll)
	}
}

func TestIntegrationLifecycleContainerIsPublishedOnlyOnLoopback(t *testing.T) {
	running := startHolder(t, directHolder(t))
	defer endRun(t, sessionOf(t, running), running)
	containers := containersPublishing(t, running.port(t))
	if len(containers) != 1 {
		t.Fatalf("containers publishing port %s = %v, want exactly one", running.port(t), containers)
	}

	output, err := exec.Command("docker", "port", containers[0], "5432/tcp").Output()
	if err != nil {
		t.Fatalf("read published addresses: %v", err)
	}

	for _, address := range strings.Fields(string(output)) {
		if !strings.HasPrefix(address, "127.0.0.1:") {
			t.Fatalf("postgres is published on %s, want loopback only", address)
		}
	}
}

func TestIntegrationLifecycleBinariesOfOneRunShareOneContainer(t *testing.T) {
	first := startHolder(t, directHolder(t))
	second := startHolder(t, directHolder(t))
	defer endRun(t, sessionOf(t, first), first, second)

	if first.port(t) != second.port(t) {
		t.Fatalf("binaries of one run used ports %s and %s, want one container", first.port(t), second.port(t))
	}
}

func TestIntegrationLifecycleSeparateRunsUseSeparateContainers(t *testing.T) {
	first := startHolder(t, holderInItsOwnRun(t))
	second := startHolder(t, holderInItsOwnRun(t))

	if first.port(t) == second.port(t) {
		t.Fatalf("two separate runs share the container on port %s", first.port(t))
	}
}

func TestIntegrationLifecycleAProvidedServerIsUsedWithoutStartingAContainer(t *testing.T) {
	provided := "postgres://postgres:disposable@127.0.0.1:1/postgres?sslmode=disable"

	reported := startHolder(t, directHolder(t, serverVariable+"="+provided))

	if reported.dsn != provided {
		t.Fatalf("server = %q, want the provided %q", reported.dsn, provided)
	}
}

func TestIntegrationLifecycleContainerIsRemovedWhenTheTestProcessIsKilled(t *testing.T) {
	killed := startHolder(t, directHolder(t))
	defer endRun(t, sessionOf(t, killed), killed)
	port := killed.port(t)
	leaked := containersPublishing(t, port)
	if len(leaked) != 1 {
		t.Fatalf("containers publishing port %s = %v, want exactly one", port, leaked)
	}
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "--force", leaked[0]).Run() })

	killed.kill()

	deadline := time.Now().Add(removalPatience)
	for len(containersPublishing(t, port)) > 0 {
		if time.Now().After(deadline) {
			t.Fatalf("container %s still running %s after its test process was killed", leaked[0], removalPatience)
		}
		time.Sleep(removalPoll)
	}
}
