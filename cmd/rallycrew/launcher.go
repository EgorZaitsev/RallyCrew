package main

import (
	"context"
	"net"
	"sync"

	"rallycrew/internal/desktop"
)

func nativeWindow(ctx context.Context, o options) error {
	ip, port, err := net.SplitHostPort(o.bind)
	if err != nil {
		return err
	}
	udpIP, udp, err := net.SplitHostPort(o.udp)
	if err != nil {
		return err
	}
	setup := desktop.Setup{Mode: o.mode, Name: o.name, Invite: o.invite, IP: ip, Port: port, UDP: udp}
	var tasks sync.WaitGroup
	defer tasks.Wait()
	return desktop.Run(ctx, ownIPv4(), setup, func(life context.Context, s desktop.Setup) (string, error) {
		next := o
		next.mode = s.Mode
		next.demo = s.Mode == "demo"
		next.name = s.Name
		next.invite = s.Invite
		next.bind = net.JoinHostPort(s.IP, s.Port)
		next.udp = net.JoinHostPort(udpIP, s.UDP)
		return session(life, next, &tasks)
	})
}
