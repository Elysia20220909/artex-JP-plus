package traffic

import (
	"errors"
	"github.com/Autumn-27/artex/containment"
	mproxy "github.com/lqqyt2423/go-mitmproxy/proxy"
	"net"
)

// Install before starting either listener. The policy belongs to the server.
func (t *Traffic) SetContainment(p *containment.Policy, gate func(int64, string, string) error) {
	t.containment = p
	t.taskGate = gate
}
func (t *Traffic) checkTask(id int64, host, kind string) error {
	if t.taskGate != nil {
		return t.taskGate(id, host, kind)
	}
	if t.connectGate == nil {
		return errors.New("接続先を判定できません")
	}
	return t.connectGate(id, host)
}
func (s *sink) ClientConnected(c *mproxy.ClientConn) {
	if s.t.containment != nil {
		s.t.clients.Store(c.Conn.RemoteAddr().String(), c.Conn)
	}
}
func (s *sink) ClientDisconnected(c *mproxy.ClientConn) {
	if s.t.containment != nil {
		s.t.clients.CompareAndDelete(c.Conn.RemoteAddr().String(), c.Conn)
		s.t.containment.Forget(c.Conn)
	}
}
func (t *Traffic) bindHTTP(id int64, remote string) error {
	if t.containment == nil {
		return nil
	}
	v, ok := t.clients.Load(remote)
	if !ok {
		return errors.New("プロキシ接続の状態を確認できません")
	}
	return t.containment.Admit(id, v.(net.Conn))
}
