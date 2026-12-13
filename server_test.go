package main

import (
	"io"
	"net"
	"net/http"
	"os"
	"testing"
	"time"
)

func TestShutdownWaitsForActiveRequestAndReleasesListener(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	started, release := make(chan struct{}), make(chan struct{})
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-release
		w.WriteHeader(http.StatusOK)
	})}
	stop, result := make(chan os.Signal, 1), make(chan error, 1)
	go func() { result <- serveUntilStopped(listener, server, stop, time.Second) }()
	clientResult := make(chan error, 1)
	go func() {
		response, err := http.Get("http://" + address)
		if err == nil {
			_, err = io.Copy(io.Discard, response.Body)
			_ = response.Body.Close()
		}
		clientResult <- err
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("request did not start")
	}
	stop <- os.Interrupt
	select {
	case err := <-result:
		t.Fatalf("shutdown did not wait for in-flight request: %v", err)
	case <-time.After(30 * time.Millisecond):
	}
	close(release)
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("shutdown did not finish")
	}
	if err := <-clientResult; err != nil {
		t.Fatal(err)
	}
	rebound, err := net.Listen("tcp", address)
	if err != nil {
		t.Fatalf("listener was not released: %v", err)
	}
	_ = rebound.Close()
}
