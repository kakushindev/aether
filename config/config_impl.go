package config

import "github.com/caarlos0/env/v11"

func NewConfig() (config Config, err error) {
	config = Config{}

	if err = env.Parse(&config); err != nil {
		return
	}

	return
}
