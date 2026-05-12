package config

import "github.com/zalando/go-keyring"

const serviceName = "internet-doctor"

func SetAPIKey(provider, key string) error {
	return keyring.Set(serviceName, provider+"-api-key", key)
}

func GetAPIKey(provider string) (string, error) {
	return keyring.Get(serviceName, provider+"-api-key")
}

func DeleteAPIKey(provider string) error {
	return keyring.Delete(serviceName, provider+"-api-key")
}
