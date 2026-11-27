package httpx

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestWriteJSON(t *testing.T) {
	recorder := httptest.NewRecorder()

	WriteJSON(recorder, http.StatusCreated, map[string]int{"id": 7})

	if recorder.Code != http.StatusCreated {
		t.Errorf("expected status 201, got %d", recorder.Code)
	}

	if got := recorder.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Errorf("unexpected Content-Type: %q", got)
	}

	if got := strings.TrimSpace(recorder.Body.String()); got != `{"id":7}` {
		t.Errorf("unexpected body: %q", got)
	}
}

func TestWriteError(t *testing.T) {
	recorder := httptest.NewRecorder()

	WriteError(recorder, http.StatusNotFound, "thing not found")

	if recorder.Code != http.StatusNotFound {
		t.Errorf("expected status 404, got %d", recorder.Code)
	}

	if got := strings.TrimSpace(recorder.Body.String()); got != `{"error":"thing not found"}` {
		t.Errorf("unexpected body: %q", got)
	}
}

func TestIsJSONContentType(t *testing.T) {
	tests := []struct {
		value string
		want  bool
	}{
		{value: "application/json", want: true},
		{value: "Application/JSON", want: true},
		{value: "application/json; charset=utf-8", want: true},
		{value: "", want: false},
		{value: "text/plain", want: false},
		{value: "application/x-www-form-urlencoded", want: false},
		{value: "application/jsonx", want: false},
		{value: "application/vnd.api+json", want: false},
		{value: "application/json;;;", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			if got := IsJSONContentType(tt.value); got != tt.want {
				t.Errorf("IsJSONContentType(%q) = %v, want %v", tt.value, got, tt.want)
			}
		})
	}
}

type decodeTarget struct {
	Name string `json:"name"`
}

func decode(body string) (decodeTarget, error) {
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))

	var target decodeTarget

	err := DecodeJSON(httptest.NewRecorder(), request, &target)

	return target, err
}

func TestDecodeJSON(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		target, err := decode(`{"name":"widget"}`)
		if err != nil {
			t.Fatalf("decode: %v", err)
		}

		if target.Name != "widget" {
			t.Errorf("unexpected value: %+v", target)
		}
	})

	t.Run("trailing whitespace is accepted", func(t *testing.T) {
		if _, err := decode("{\"name\":\"widget\"}\n  \n"); err != nil {
			t.Fatalf("decode: %v", err)
		}
	})

	invalid := []struct {
		name string
		body string
	}{
		{name: "empty body", body: ""},
		{name: "malformed", body: `{"name":`},
		{name: "unknown field", body: `{"name":"x","extra":true}`},
		{name: "wrong type", body: `{"name":123}`},
		{name: "multiple values", body: `{"name":"a"}{"name":"b"}`},
		{name: "trailing garbage", body: `{"name":"a"}garbage`},
		{name: "array instead of object", body: `[1,2]`},
	}

	for _, tt := range invalid {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := decode(tt.body); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestDecodeJSONOversizedBody(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{
			name: "inside the first value",
			body: `{"name":"` + strings.Repeat("a", MaxRequestBodyBytes) + `"}`,
		},
		{
			name: "after the first value",
			body: `{"name":"a"}` + strings.Repeat(" ", MaxRequestBodyBytes),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := decode(tt.body)

			var maxBytesError *http.MaxBytesError

			if !errors.As(err, &maxBytesError) {
				t.Fatalf("expected *http.MaxBytesError, got %v", err)
			}
		})
	}
}

func TestParsePathID(t *testing.T) {
	valid := map[string]uint64{
		"1":                    1,
		"42":                   42,
		"18446744073709551615": 18446744073709551615,
	}

	for value, want := range valid {
		t.Run(value, func(t *testing.T) {
			got, err := ParsePathID(value)
			if err != nil {
				t.Fatalf("ParsePathID(%q): %v", value, err)
			}

			if got != want {
				t.Errorf("ParsePathID(%q) = %d, want %d", value, got, want)
			}
		})
	}

	for _, value := range []string{"", "0", "-1", "abc", "1.5", "+1x", "18446744073709551616"} {
		t.Run("invalid "+value, func(t *testing.T) {
			if _, err := ParsePathID(value); !errors.Is(err, ErrInvalidID) {
				t.Errorf("ParsePathID(%q) error = %v, want ErrInvalidID", value, err)
			}
		})
	}
}

func TestParseQueryInt(t *testing.T) {
	valid := []struct {
		name  string
		query url.Values
		want  int
	}{
		{name: "missing", query: url.Values{}, want: 0},
		{name: "present", query: url.Values{"limit": {"50"}}, want: 50},
		{name: "negative", query: url.Values{"limit": {"-1"}}, want: -1},
		{name: "zero", query: url.Values{"limit": {"0"}}, want: 0},
	}

	for _, tt := range valid {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseQueryInt(tt.query, "limit")
			if err != nil {
				t.Fatalf("ParseQueryInt: %v", err)
			}

			if got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}

	invalid := []struct {
		name    string
		query   url.Values
		message string
	}{
		{name: "repeated", query: url.Values{"limit": {"1", "2"}}, message: "must not be repeated"},
		{name: "text", query: url.Values{"limit": {"abc"}}, message: "must be an integer"},
		{name: "empty", query: url.Values{"limit": {""}}, message: "must be an integer"},
		{name: "decimal", query: url.Values{"limit": {"1.5"}}, message: "must be an integer"},
		{name: "overflow", query: url.Values{"limit": {"99999999999999999999"}}, message: "must be an integer"},
	}

	for _, tt := range invalid {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseQueryInt(tt.query, "limit")
			if err == nil {
				t.Fatal("expected an error")
			}

			if !strings.Contains(err.Error(), tt.message) {
				t.Errorf("error %q does not contain %q", err, tt.message)
			}
		})
	}

	t.Run("error does not echo the supplied value", func(t *testing.T) {
		_, err := ParseQueryInt(url.Values{"limit": {"<script>"}}, "limit")
		if err == nil || strings.Contains(err.Error(), "<script>") {
			t.Errorf("error must not echo client input, got %v", err)
		}
	})
}
