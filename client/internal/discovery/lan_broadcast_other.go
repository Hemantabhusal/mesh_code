//go:build !unix

package discovery

import "net"

func lanBroadcastListenConfig() net.ListenConfig {
	return net.ListenConfig{}
}
