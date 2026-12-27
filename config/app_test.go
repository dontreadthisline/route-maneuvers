package config

import (
	"flag"
	"testing"
)

func TestListen(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, "127.0.0.1:8402"},
		{[]string{"-listen", ":1234"}, ":1234"},
	} {
		c, err := Parse(flag.NewFlagSet("test", flag.ContinueOnError), tc.args)
		if err != nil || c.Listen != tc.want {
			t.Fatalf("%v: %q, %v", tc.args, c.Listen, err)
		}
	}
}
