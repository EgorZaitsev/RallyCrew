package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"time"

	"rallycrew/internal/history"
	"rallycrew/internal/room"
	"rallycrew/internal/telemetry"
	"rallycrew/internal/transport"
)

type options struct {
	mode, bind, udp, db, invite, name, capture, replay string
	demo, noBrowser                                    bool
}

func defaults() options { return options{bind: "127.0.0.1:8787", udp: "127.0.0.1:20777"} }

func main() {
	if len(os.Args) > 1 {
		attachParentConsole()
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := run(ctx, os.Args[1:]); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return nativeWindow(ctx, defaults())
	}
	o := defaults()
	o.mode = args[0]
	o.demo = o.mode == "demo"
	if o.mode != "demo" && o.mode != "host" && o.mode != "join" && o.mode != "record" {
		return errors.New("RallyCrew: запустите без аргументов для выбора комнаты или используйте demo | host | join | record с -help")
	}
	fs := flag.NewFlagSet(o.mode, flag.ContinueOnError)
	fs.StringVar(&o.bind, "listen", o.bind, "локальный IPv4:порт комнаты")
	fs.StringVar(&o.udp, "udp", o.udp, "локальный UDP игры")
	fs.StringVar(&o.invite, "invite", "", "ссылка на комнату")
	fs.StringVar(&o.db, "db", "", "путь SQLite на хосте")
	fs.StringVar(&o.name, "name", "", "имя участника")
	fs.StringVar(&o.capture, "capture", "", "новый файл сырых пакетов")
	fs.StringVar(&o.replay, "replay", "", "воспроизвести захват вместо UDP")
	fs.BoolVar(&o.noBrowser, "no-browser", false, "вывести ссылку и работать без окна")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if o.capture != "" && o.replay != "" {
		return errors.New("Используйте либо -capture, либо -replay за один запуск")
	}
	if o.mode == "record" {
		if o.capture == "" {
			return errors.New("Укажите -capture путь к новому файлу")
		}
		return source(ctx, o, func(telemetry.Sample) {})
	}
	if !o.noBrowser {
		return nativeWindow(ctx, o)
	}
	var tasks sync.WaitGroup
	defer tasks.Wait()
	link, err := session(ctx, o, &tasks)
	if err != nil {
		return err
	}
	fmt.Println("Личный экран:", link)

	<-ctx.Done()
	return nil
}
func dbPath(o options) (string, error) {
	if o.db != "" {
		return o.db, nil
	}
	folder, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	folder = filepath.Join(folder, "RallyCrew")
	if err = os.MkdirAll(folder, 0700); err != nil {
		return "", err
	}
	file := "history.sqlite"
	if o.demo {
		file = "demo.sqlite"
	}
	return filepath.Join(folder, file), nil
}
func session(parent context.Context, o options, tasks *sync.WaitGroup) (string, error) {
	ctx, cancel := context.WithCancel(parent)
	var client *transport.Client
	var err error
	if o.mode == "join" {
		client, err = transport.Join(ctx, o.invite, o.name)
		if err != nil {
			cancel()
			return "", err
		}
		o.demo = client.Demo
	} else {
		host, _, err := net.SplitHostPort(o.bind)
		if err != nil || net.ParseIP(host).To4() == nil || net.ParseIP(host).IsUnspecified() {
			cancel()
			return "", errors.New("Укажите IPv4 выбранного интерфейса и порт")
		}
		listener, err := net.Listen("tcp4", o.bind)
		if err != nil {
			cancel()
			return "", err
		}
		path, err := dbPath(o)
		if err != nil {
			cancel()
			listener.Close()
			return "", err
		}
		store, err := history.Open(path)
		if err != nil {
			cancel()
			listener.Close()
			return "", err
		}
		r := room.New(store, o.demo)
		server := transport.New(r, store, "http://"+listener.Addr().String(), o.demo)
		if err = r.Presence("a", o.name, true); err != nil {
			cancel()
			listener.Close()
			store.Close()
			return "", err
		}
		client = server.HostClient()
		web := &http.Server{BaseContext: func(net.Listener) context.Context { return ctx }, Handler: server.Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second}
		tasks.Go(func() {
			if err := web.Serve(listener); err != nil && err != http.ErrServerClosed {
				fmt.Println(err)
				cancel()
			}
		})
		tasks.Go(func() {
			<-ctx.Done()
			web.Close()
			attempt := r.Snapshot().Attempt
			if attempt.Status == "running" {
				_ = r.Interrupt("a", attempt.ID)
			}
			store.Close()
		})

		fmt.Println("Приглашение:", server.Invite)
		if o.demo {
			if _, err = r.Start("a", ""); err != nil {
				cancel()
				return "", err
			}
		}
	}
	var feed transport.Feed
	var startReplay func(string)
	if !o.demo {
		var once sync.Once
		start := func() {
			tasks.Go(func() {
				err := source(ctx, o, feed.Put)
				if err != nil && ctx.Err() == nil {
					feed.Failed(err)
					fmt.Fprintln(os.Stderr, "Источник телеметрии:", err)
				}
			})
		}
		if o.replay == "" {
			start()
		} else {
			startReplay = func(string) { once.Do(start) }
		}
	}
	tasks.Go(func() { defer cancel(); client.Run(ctx, &feed, o.demo, startReplay) })
	return client.ViewURL, nil
}
func source(ctx context.Context, o options, emit func(telemetry.Sample)) error {
	if o.replay != "" {
		f, err := os.Open(o.replay)
		if err != nil {
			return err
		}
		defer f.Close()
		return telemetry.Replay(ctx, f, emit)
	}
	host, _, err := net.SplitHostPort(o.udp)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		return errors.New("Для UDP укажите loopback-адрес, например 127.0.0.1:20777")
	}
	var w io.Writer
	if o.capture != "" {
		f, err := os.OpenFile(o.capture, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		defer f.Close()
		w = f
	}
	fmt.Println("Ожидание UDP на", o.udp)
	return telemetry.RunUDP(ctx, o.udp, w, emit)
}
func ownIPv4() []string {
	ips := []string{"127.0.0.1"}
	addresses, _ := net.InterfaceAddrs()
	for _, a := range addresses {
		ip, _, err := net.ParseCIDR(a.String())
		if err == nil && ip.To4() != nil && !ip.IsLoopback() {
			ips = append(ips, ip.String())
		}
	}
	return ips
}
