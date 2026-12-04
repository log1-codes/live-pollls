package db

import "testing"

func TestConnectRedisRedissURL(t *testing.T) {
	client, err := ConnectRedis("rediss://user:password@redis.example.com:6380/2")
	if err != nil {
		t.Fatalf("ConnectRedis() error = %v", err)
	}
	defer func() {
		if err := client.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	}()

	options := client.Options()
	if options.TLSConfig == nil {
		t.Fatal("expected TLS to be configured for rediss:// URL")
	}
	if got, want := options.Addr, "redis.example.com:6380"; got != want {
		t.Errorf("Addr = %q, want %q", got, want)
	}
	if got, want := options.DB, 2; got != want {
		t.Errorf("DB = %d, want %d", got, want)
	}
}

func TestConnectRedisInvalidURL(t *testing.T) {
	if _, err := ConnectRedis("not-a-redis-url"); err == nil {
		t.Fatal("expected an error for an invalid Redis URL")
	}
}
