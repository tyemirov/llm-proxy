// Package testhttp constructs explicit bearer-authenticated HTTP test requests.
package testhttp

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
)

// BearerRequest constructs an in-process request with a tenant bearer header.
func BearerRequest(method, address string, body io.Reader, secret string) *http.Request {
	request := httptest.NewRequest(method, address, body)
	request.Header.Set("Authorization", "Bearer "+secret)
	return request
}

// NewBearerRequest constructs a network request with a tenant bearer header.
func NewBearerRequest(method, address string, body io.Reader, secret string) (*http.Request, error) {
	request, err := http.NewRequest(method, address, body)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+secret)
	return request, nil
}

// Get executes an authenticated GET through the selected HTTP client.
func Get(client *http.Client, address, secret string) (*http.Response, error) {
	request, err := NewBearerRequest(http.MethodGet, address, nil, secret)
	if err != nil {
		return nil, err
	}
	return client.Do(request)
}

// Post executes an authenticated POST through the selected HTTP client.
func Post(client *http.Client, address, contentType string, body io.Reader, secret string) (*http.Response, error) {
	request, err := NewBearerRequest(http.MethodPost, address, body, secret)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", contentType)
	return client.Do(request)
}

// NewBearerRequestWithContext constructs a cancellable network request with a tenant bearer header.
func NewBearerRequestWithContext(ctx context.Context, method, address string, body io.Reader, secret string) (*http.Request, error) {
	request, err := NewBearerRequest(method, address, body, secret)
	if err != nil {
		return nil, err
	}
	return request.WithContext(ctx), nil
}
