package iterate

import (
	"bytes"
	"errors"
	"fmt"
	"go/format"
	"go/version"
	"io/fs"
	"os"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/semver"
)

// Never run external package managers during generation. The user can review
// the dependency change before resolving checksums via go mod tidy.
func (p *Plan) requireCommon() error {
	src, err := read("go.mod")
	if err != nil {
		return err
	}
	m, err := modfile.Parse("go.mod", src, nil)
	if err != nil {
		return err
	}
	if m.Go == nil || version.Compare("go"+m.Go.Version, "go1.24") < 0 {
		return fmt.Errorf("go-common 需要 go.mod 声明 Go 1.24+")
	}
	for _, r := range m.Require {
		if r.Mod.Path == common {
			if semver.Compare(r.Mod.Version, "v0.2.1") < 0 {
				return fmt.Errorf("请先升级 go-common 至 v0.2.1 或更高版本")
			}
			return nil
		}
	}
	if err = m.AddRequire(common, "v0.2.1"); err != nil {
		return err
	}
	body, err := m.Format()
	if err != nil {
		return err
	}
	for _, v := range *p {
		if v.Action == "update" {
			return fmt.Errorf("请先运行 go get %s@v0.2.1 恢复依赖", common)
		}
	}
	*p = append(*p, Change{Action: "update", Path: "go.mod", before: src, content: body})
	return nil
}

const jobsDir = "internal/jobs"
const jobsIndex = jobsDir + "/registry_gen.go"
const workerFile = "cmd/worker/main.go"

func asyncNames(name string) (string, string, error) {
	group, slug, _ := strings.Cut(name, "/")
	if !nameRE.MatchString(group) || !nameRE.MatchString(slug) {
		return "", "", fmt.Errorf("名称应为 users/disabled 或 orders/send_receipt")
	}
	return exported(group) + exported(slug), group + "_" + slug, nil
}

func MakeEvent(name string) (Plan, error) {
	id, base, err := asyncNames(name)
	if err != nil {
		return nil, err
	}
	topic := strings.ReplaceAll(name, "/", ".")
	p := Plan{}
	body := fmt.Sprintf(`package events
 import "github.com/Martindeeepdark/go-common/eventbus"
 type %[1]s struct { ID string }
 const %[1]sTopic = %[2]q
 func(e %[1]s) Publish(bus eventbus.Bus){ bus.Publish(%[1]sTopic,e) }
 func On%[1]s(bus eventbus.Bus,fn func(%[1]s))error{return bus.Subscribe(%[1]sTopic,fn)}
 `, id, topic)
	path := "internal/events/" + base + "_event"
	if err := p.create(path+".go", []byte(body)); err != nil {
		return nil, err
	}
	test := fmt.Sprintf(`package events
 import(
 "testing"
 "github.com/Martindeeepdark/go-common/eventbus"
 )
 func Test%[1]sEvent(t *testing.T){
 bus:=eventbus.NewEventBus()
 var got string
 if err:=On%[1]s(bus,func(e %[1]s){got=e.ID});err!=nil{t.Fatal(err)}
 %[1]s{ID:"42"}.Publish(bus)
 if got!="42"{t.Fatalf("event ID = %%q",got)}
 }
 `, id)
	if err = p.create(path+"_test.go", []byte(test)); err != nil {
		return nil, err
	}
	if err = p.requireCommon(); err != nil {
		return nil, err
	}
	return p, nil
}

// Producers and workers use the same explicit, deterministic registry.
// No global queue and no init-time connections.
func jobTypes() (map[string]string, []string, error) {
	found := map[string]string{}
	var pendingFiles []string
	entries, err := os.ReadDir(jobsDir)
	if errors.Is(err, fs.ErrNotExist) {
		return found, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	for _, d := range entries {
		if !strings.HasSuffix(d.Name(), "_job.go") {
			continue
		}
		path := jobsDir + "/" + d.Name()
		b, err := read(path)
		if err != nil {
			return nil, nil, err
		}
		for _, line := range strings.Split(string(b), "\n") {
			if !strings.HasPrefix(line, "// go-start:job ") {
				continue
			}
			id, _, err := asyncNames(strings.TrimPrefix(line, "// go-start:job "))
			if err != nil || found[id] != "" {
				return nil, nil, fmt.Errorf("无效或重复的任务声明 %s", path)
			}
			found[id] = path
			if bytes.Contains(b, []byte(pending)) || bytes.Contains(b, []byte(`errors.New("job not implemented")`)) {
				pendingFiles = append(pendingFiles, path)
			}
		}
	}
	return found, pendingFiles, nil
}

func jobRegistry(types map[string]string) ([]byte, error) {
	var sorted []string
	for id := range types {
		sorted = append(sorted, id)
	}
	slices.Sort(sorted)
	var b strings.Builder
	b.WriteString(`package jobs
 import "github.com/Martindeeepdark/go-common/queue"
 func New(driver queue.Driver,middleware ...queue.Middleware)(*queue.Queue,error){
 q,err:=queue.New(driver`)
	for _, id := range sorted {
		fmt.Fprintf(&b, ",%s{}", id)
	}
	b.WriteString(")\nif err!=nil{return nil,err}\nq.Use(middleware...)\nreturn q,nil\n}\n")
	return format.Source([]byte(b.String()))
}

func MakeJob(name string) (Plan, error) {
	mod, err := modulePath()
	if err != nil {
		return nil, err
	}
	id, base, err := asyncNames(name)
	if err != nil {
		return nil, err
	}
	found, _, err := jobTypes()
	if err != nil {
		return nil, err
	}
	if old := found[id]; old != "" {
		return nil, fmt.Errorf("任务已存在 %s", old)
	}
	p := Plan{}
	file := jobsDir + "/" + base + "_job.go"
	found[id] = file
	body := fmt.Sprintf(`package jobs
 import (
 "context"
 "errors"
 "time"
 "github.com/Martindeeepdark/go-common/queue"
 )
 // go-start:job %[1]s
 type %[2]s struct { ID string }
 func(%[2]s) JobName()string{return %[3]q}
 func(%[2]s) JobOptions() queue.Options{
 return queue.Options{Queue:"default",Tries:3,Backoff:[]time.Duration{time.Second,5*time.Second},Timeout:30*time.Second}
 }
 func(j %[2]s) Handle(ctx context.Context)error{
 // TODO(go-start): implement idempotent business logic before enabling the worker.
 return errors.New("job not implemented")
 }
 func(j %[2]s) Dispatch(ctx context.Context,q *queue.Queue)(queue.JobID,error){
 return q.Dispatch(ctx,j)
 }
 `, name, id, strings.ReplaceAll(name, "/", "."))
	if err = p.create(file, []byte(body)); err != nil {
		return nil, err
	}
	if _, err = read(jobsIndex); errors.Is(err, fs.ErrNotExist) {
		if err = p.create(workerFile, []byte(fmt.Sprintf(worker, mod+"/internal/jobs"))); err != nil {
			return nil, err
		}
		if err = p.create(jobsDir+"/queue_test.go", []byte(queueTest)); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	registry, err := jobRegistry(found)
	if err != nil {
		return nil, err
	}
	if err = p.generatedFile(jobsIndex, registry); err != nil {
		return nil, err
	}
	if err = p.requireCommon(); err != nil {
		return nil, err
	}
	return p, nil
}

func checkJobs() []string {
	types, pendingFiles, err := jobTypes()
	if err != nil {
		return []string{err.Error()}
	}
	index, err := read(jobsIndex)
	if len(types) == 0 && errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	var issues []string
	for _, file := range pendingFiles {
		issues = append(issues, file+" 的 Handle 仍为待实现任务")
	}
	body, e := jobRegistry(types)
	if err != nil || e != nil || !bytes.Equal(index, signed(body)) {
		issues = append(issues, "任务注册表与源码不一致，请核对 "+jobsIndex)
	}
	if _, err = read(workerFile); err != nil {
		issues = append(issues, "缺失 "+workerFile)
	}
	return issues
}

const worker = `package main
import(
 "context"
 "log"
 "log/slog"
 "os"
 "os/signal"
 "syscall"
 "time"
 "github.com/Martindeeepdark/go-common/queue"
 "github.com/Martindeeepdark/go-common/queue/redisqueue"
 "github.com/redis/go-redis/v9"
 %q
)
func main(){
 prefix:=os.Getenv("QUEUE_PREFIX")
 opt,err:=redis.ParseURL(os.Getenv("REDIS_URL"))
 if err!=nil||prefix==""{log.Fatal("set REDIS_URL and a service-specific QUEUE_PREFIX")}
 client:=redis.NewClient(opt)
 defer client.Close()
 ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM)
 defer stop()
 if err:=client.Ping(ctx).Err();err!=nil{log.Fatal("Redis unavailable")}
 q,err:=jobs.New(redisqueue.New(client,prefix),queue.Observe(func(ctx context.Context,job queue.Info,d time.Duration,err error){
 slog.InfoContext(ctx,"queue","name",job.Name,"attempt",job.Attempt,"elapsed",d,"failed",err!=nil)
 }))
 if err!=nil{log.Fatal(err)}
 if err=q.Worker("default").WithConcurrency(4).Run(ctx);err!=nil{log.Fatal(err)}
}
`

const queueTest = `package jobs
import (
 "context"
 "testing"
 "time"
 "github.com/Martindeeepdark/go-common/queue"
 "github.com/Martindeeepdark/go-common/queue/redisqueue"
 "github.com/alicebob/miniredis/v2"
 "github.com/redis/go-redis/v9"
)
type smokeJob struct{ ID string }
func(smokeJob) JobName()string{return "go-start.smoke"}
func(j smokeJob)Handle(ctx context.Context)error{
 if j.ID!="42"{return context.Canceled}
 return nil
}
func TestWorkerRoundTrip(t *testing.T){
 srv:=miniredis.RunT(t)
 client:=redis.NewClient(&redis.Options{Addr:srv.Addr()})
 defer client.Close()
 ctx,stop:=context.WithTimeout(context.Background(),5*time.Second)
 defer stop()
 done:=make(chan error,1)
 q,err:=New(redisqueue.New(client,"test"),queue.Observe(func(ctx context.Context,info queue.Info,d time.Duration,err error){
 if info.Attempt>0{done<-err;stop()}
 }))
 if err!=nil{t.Fatal(err)}
 if err=q.Register(smokeJob{});err!=nil{t.Fatal(err)}
 if _,err=q.Dispatch(ctx,smokeJob{ID:"42"});err!=nil{t.Fatal(err)}
 if err=q.Worker("default").Run(ctx);err!=nil{t.Fatal(err)}
 select{case err:=<-done:if err!=nil{t.Fatal(err)};default:t.Fatal("worker did not consume the dispatched job")}
}
`
