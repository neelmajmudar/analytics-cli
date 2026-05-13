package apiclient

import (
	"errors"
	"net"
	"net/url"
	"testing"

	"github.com/neelmajmudar/analytics-cli/internal/cliexit"
)

func TestMapStatus_Success(t *testing.T) {
	for _, code := range []int{200, 201, 204, 299} {
		if err := MapStatus(code, nil); err != nil {
			t.Errorf("status %d: expected nil, got %v", code, err)
		}
	}
}

func TestMapStatus_Codes(t *testing.T) {
	cases := []struct {
		status int
		want   int
	}{
		{400, cliexit.BadInput},
		{401, cliexit.Auth},
		{403, cliexit.Auth},
		{404, cliexit.NotFound},
		{409, cliexit.Backend},
		{500, cliexit.Backend},
		{502, cliexit.Backend},
	}
	for _, c := range cases {
		err := MapStatus(c.status, []byte(`{"error":"boom"}`))
		var ce *cliexit.Error
		if !errors.As(err, &ce) {
			t.Fatalf("status %d: expected *cliexit.Error, got %T", c.status, err)
		}
		if ce.Code != c.want {
			t.Errorf("status %d: want code %d, got %d", c.status, c.want, ce.Code)
		}
	}
}

func TestMapTransport_Nil(t *testing.T) {
	if err := MapTransport(nil); err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
}

func TestMapTransport_PreservesExisting(t *testing.T) {
	existing := cliexit.Newf(cliexit.NotFound, "x")
	got := MapTransport(existing)
	if !errors.Is(got, existing) {
		t.Fatalf("expected pass-through, got %v", got)
	}
}

func TestMapTransport_NetworkError(t *testing.T) {
	urlErr := &url.Error{Op: "Get", URL: "http://x", Err: &net.OpError{Op: "dial"}}
	err := MapTransport(urlErr)
	var ce *cliexit.Error
	if !errors.As(err, &ce) || ce.Code != cliexit.Network {
		t.Fatalf("expected Network exit code, got %v (%T)", err, err)
	}
}
