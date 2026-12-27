package config

import "flag"

type Config struct {
	Listen string
}

func Parse(fs *flag.FlagSet, args []string) (Config, error) {
	var c Config
	fs.StringVar(&c.Listen, "listen", "127.0.0.1:8402", "HTTP address")
	err := fs.Parse(args)
	return c, err
}
