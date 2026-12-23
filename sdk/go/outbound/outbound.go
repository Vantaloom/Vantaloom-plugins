// Package outbound 让插件按用户设置的代理访问外网。代理解析不出来就报错，不会悄悄改成直连，也不看本机的 HTTP_PROXY。
//
//	client := &http.Client{Transport: outbound.Transport(outbound.Proxies(env), outbound.Default)}
package outbound

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"connectrpc.com/connect"

	commonv1 "vantaloom.dev/proto/gen/vantaloom/common/v1"
	npv1 "vantaloom.dev/proto/gen/vantaloom/plugins/network_proxy/v1"
	"vantaloom.dev/proto/gen/vantaloom/plugins/network_proxy/v1/network_proxyv1connect"
	"vantaloom.dev/sdk/go/node"
	"vantaloom.dev/sdk/go/plugin"
	"vantaloom.dev/sdk/go/transport"
)

// Default 是用户在「网络与代理」里选的默认代理。
const Default = "default"

// Proxies 连到代理插件。没有内核时（单元测试）返回 nil，表示一律直连。
func Proxies(env plugin.RuntimeEnv) network_proxyv1connect.NetworkProxyServiceClient {
	if env.KernelURL == "" {
		return nil
	}
	return network_proxyv1connect.NewNetworkProxyServiceClient(env.CapabilityClient("network.proxy"), env.KernelURL, transport.DefaultConnectOptions()...)
}

// ProxyURL 是现在要走的代理地址，nil 表示直连。
func ProxyURL(ctx context.Context, proxies network_proxyv1connect.NetworkProxyServiceClient, id string) (*url.URL, error) {
	if proxies == nil {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second) // 代理插件可能要先启动
	defer cancel()
	res, err := proxies.ResolveLocalProxyEndpoint(ctx, connect.NewRequest(&npv1.ResolveLocalProxyEndpointRequest{
		Target: &commonv1.NodeTarget{NodeId: node.LocalID}, ProxyId: id,
	}))
	if err != nil {
		var reason *connect.Error
		if errors.As(err, &reason) {
			err = errors.New(reason.Message())
		}
		return nil, fmt.Errorf("代理用不了：%w", err)
	}
	if res.Msg.GetDirect() {
		return nil, nil
	}
	via, err := url.Parse(strings.TrimSpace(res.Msg.GetHttpProxyUrl()))
	if err != nil || via.Host == "" {
		return nil, errors.New("代理用不了：没有给出有效的地址")
	}
	return via, nil
}

// Transport 每次请求都按当时的设置走代理，用户改了代理不用重建。本机地址不走代理。
func Transport(proxies network_proxyv1connect.NetworkProxyServiceClient, id string) *http.Transport {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = Proxy(proxies, id)
	return tr
}

// Proxy 给自己配置 http.Transport 的插件用。
func Proxy(proxies network_proxyv1connect.NetworkProxyServiceClient, id string) func(*http.Request) (*url.URL, error) {
	return func(r *http.Request) (*url.URL, error) {
		host := r.URL.Hostname()
		if ip, err := netip.ParseAddr(host); strings.EqualFold(host, "localhost") || err == nil && ip.Unmap().IsLoopback() {
			return nil, nil
		}
		return ProxyURL(r.Context(), proxies, id)
	}
}

// Reason 说明请求为什么没成功，只写出主机名：完整地址里可能带着密钥。
func Reason(err error) error {
	var request *url.Error
	if !errors.As(err, &request) {
		return err
	}
	host := "服务器"
	if u, parseErr := url.Parse(request.URL); parseErr == nil && u.Host != "" {
		host = u.Host
	}
	var connection *net.OpError
	switch {
	case errors.As(err, &connection) && connection.Op == "proxyconnect":
		return errors.New("代理连不上")
	case request.Timeout():
		return fmt.Errorf("%s 没有响应", host)
	}
	return fmt.Errorf("连不上 %s：%w", host, request.Err)
}
