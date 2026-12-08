package cmux

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"os"
	"path"
	"sync"
	"sync/atomic"
	"time"

	"github.com/soheilhy/cmux"
	"go.uber.org/zap"

	"github.com/gstones/moke-kit/server/tools"
)

var (
	httpMatcher     cmux.Matcher
	grpcMatchWriter cmux.MatchWriter
	wsl             cmux.Matcher
)

func init() {
	grpcMatchWriter = cmux.HTTP2MatchHeaderFieldSendSettings("content-type", "application/grpc")
	wsl = cmux.HTTP1HeaderField("Upgrade", "websocket")
	httpMatcher = cmux.HTTP1Fast()
}

// ConnectionMux is the struct for the connection mux.
// https://github.com/soheilhy/cmux
type ConnectionMux struct {
	logger     *zap.Logger
	listenerMu sync.Mutex
	listener   net.Listener
	mux        cmux.CMux
	port       int32
	tlsConfig  *tls.Config
	tlsCleanup func()
}

// GrpcListener returns the grpc listener from the connection mux.
func (cm *ConnectionMux) GrpcListener() (net.Listener, error) {
	return cm.matchListener(func(mux cmux.CMux) net.Listener {
		return mux.MatchWithWriters(grpcMatchWriter)
	})
}

// WSListener returns the websocket listener from the connection mux.
func (cm *ConnectionMux) WSListener() (net.Listener, error) {
	return cm.matchListener(func(mux cmux.CMux) net.Listener {
		return mux.Match(wsl)
	})
}

// HTTPListener returns the http listener from the connection mux.
func (cm *ConnectionMux) HTTPListener() (net.Listener, error) {
	return cm.matchListener(func(mux cmux.CMux) net.Listener {
		return mux.Match(httpMatcher)
	})
}

func (cm *ConnectionMux) matchListener(match func(cmux.CMux) net.Listener) (net.Listener, error) {
	cm.listenerMu.Lock()
	defer cm.listenerMu.Unlock()

	if err := cm.ensureInitialized(); err != nil {
		return nil, err
	}
	return match(cm.mux), nil
}

func (cm *ConnectionMux) ensureInitialized() error {
	if cm.mux != nil {
		return nil
	}
	return cm.init()
}

func (cm *ConnectionMux) init() error {
	if listener, err := net.Listen("tcp", fmt.Sprintf(":%d", cm.port)); err != nil {
		return err
	} else {
		if cm.tlsConfig != nil {
			listener = tls.NewListener(listener, cm.tlsConfig)
		}
		cm.listener = listener
		cm.mux = cmux.New(listener)
	}
	return nil
}

// StartServing starts the connection mux.
func (cm *ConnectionMux) StartServing(_ context.Context) error {
	go func() {
		if err := cm.mux.Serve(); err != nil {
			cm.logger.Error(
				"failed to serve",
				zap.Any("listener", cm.listener),
				zap.Error(err),
			)
		} else {
			cm.logger.Info(
				"multiplexing traffic",
				zap.String("network", cm.listener.Addr().Network()),
				zap.String("address", cm.listener.Addr().String()),
				zap.Int32("port", cm.port),
				zap.Bool("tls", cm.tlsConfig != nil),
			)
		}
	}()
	return nil
}

// StopServing stops the connection mux.
func (cm *ConnectionMux) StopServing(_ context.Context) error {
	if cm.tlsCleanup != nil {
		cm.tlsCleanup()
		cm.tlsCleanup = nil
	}
	if cm.mux != nil {
		cm.mux.Close()
	}
	return nil
}

// makeTLSConfig builds a TLS config for the connection mux.
// When requireClientCert is true, clients must present a cert signed by clientCa.
// When requireClientCert is false, only server TLS is enabled (clientCa may be empty).
func makeTLSConfig(
	logger *zap.Logger,
	tlsCert, tlsKey string,
	clientCa string,
	requireClientCert bool,
) (*tls.Config, func(), error) {
	cert, err := tls.LoadX509KeyPair(tlsCert, tlsKey)
	if err != nil {
		return nil, nil, err
	}

	tlsCertValue := atomic.Value{}
	tlsCertValue.Store(cert)
	p, _ := path.Split(tlsCert)
	destroy, err := tools.Watch(logger, p, time.Second*10, func() {
		logger.Info("service reloading x509 key pair")
		c, err := tls.LoadX509KeyPair(tlsCert, tlsKey)
		if err != nil {
			logger.Error("service failed to load x509 key pair", zap.Error(err))
			return
		}
		tlsCertValue.Store(c)
	})
	if err != nil {
		return nil, nil, err
	}

	tlsConfig := &tls.Config{
		MinVersion: tls.VersionTLS12,
		GetCertificate: func(info *tls.ClientHelloInfo) (*tls.Certificate, error) {
			c := tlsCertValue.Load()
			if c == nil {
				return nil, fmt.Errorf("certificate not loaded")
			}
			res := c.(tls.Certificate)
			return &res, nil
		},
	}

	if requireClientCert {
		if clientCa == "" {
			destroy()
			return nil, nil, fmt.Errorf("client CA certificate is required for mTLS")
		}
		caBytes, err := os.ReadFile(clientCa)
		if err != nil {
			destroy()
			return nil, nil, err
		}
		ca := x509.NewCertPool()
		if ok := ca.AppendCertsFromPEM(caBytes); !ok {
			destroy()
			return nil, nil, fmt.Errorf("failed to parse %v ", clientCa)
		}
		tlsConfig.ClientAuth = tls.RequireAndVerifyClientCert
		tlsConfig.ClientCAs = ca
	} else {
		tlsConfig.ClientAuth = tls.NoClientCert
	}

	return tlsConfig, destroy, nil
}
