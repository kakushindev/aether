package config

import "github.com/caarlos0/env/v10"

func NewConfig() (config Config, err error) {
	config = Config{}

	if err = env.Parse(&config); err != nil {
		return
	}

	return
}
