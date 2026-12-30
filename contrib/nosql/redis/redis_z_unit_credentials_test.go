// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// Tests static and dynamic credentials for Redis connections.

package redis_test

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/gogf/gf/v2/database/gredis"
	"github.com/gogf/gf/v2/test/gtest"

	gfredis "github.com/gogf/gf/contrib/nosql/redis/v2"
)

// Test_New_StaticCredentials checks that New keeps the configured username and password.
func Test_New_StaticCredentials(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		adapter := gfredis.New(&gredis.Config{User: "user", Pass: "password"})
		defer func() { t.AssertNil(adapter.Close(ctx)) }()

		opts := adapter.Client().(*goredis.Client).Options()
		t.AssertNil(opts.CredentialsProviderContext)
		t.Assert(opts.Username, "user")
		t.Assert(opts.Password, "password")
	})
}

// Test_NewWithCredentialsProvider checks that each client can fetch updated credentials.
func Test_NewWithCredentialsProvider(t *testing.T) {
	type passwordKey struct{}

	for _, config := range []gredis.Config{
		{Address: "127.0.0.1:6379"},
		{Address: "127.0.0.1:6379", Cluster: true},
		{Address: "127.0.0.1:26379", MasterName: "mymaster"},
	} {
		gtest.C(t, func(t *gtest.T) {
			adapter := gfredis.NewWithCredentialsProvider(&config, func(ctx context.Context) (string, string, error) {
				return "user", ctx.Value(passwordKey{}).(string), nil
			})
			defer func() { t.AssertNil(adapter.Close(ctx)) }()

			var provider func(context.Context) (string, string, error)
			if config.Cluster {
				provider = adapter.Client().(*goredis.ClusterClient).Options().CredentialsProviderContext
			} else {
				provider = adapter.Client().(*goredis.Client).Options().CredentialsProviderContext
			}
			t.AssertNE(provider, nil)
			for _, password := range []string{"initial", "rotated"} {
				user, pass, err := provider(context.WithValue(ctx, passwordKey{}, password))
				t.AssertNil(err)
				t.Assert(user, "user")
				t.Assert(pass, password)
			}
		})
	}
}

// Test_NewWithCredentialsProvider_Error checks that a connection reports the provider error.
func Test_NewWithCredentialsProvider_Error(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		// The provider runs after dialing and before the Redis handshake.
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		t.AssertNil(err)
		defer func() { t.AssertNil(listener.Close()) }()

		var (
			called      bool
			providerErr = errors.New("credentials unavailable")
			config      = &gredis.Config{Address: listener.Addr().String(), ReadTimeout: time.Second}
			adapter     = gfredis.NewWithCredentialsProvider(config, func(context.Context) (string, string, error) {
				called = true
				return "", "", providerErr
			})
		)
		defer func() { t.AssertNil(adapter.Close(ctx)) }()

		t.Assert(called, false)
		_, err = adapter.Do(ctx, "PING")
		t.Assert(errors.Is(err, providerErr), true)
	})
}
