/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package auth

import "os"

func loadFromEnv() *Credential {
	apiKey := os.Getenv(envHWAPIKey)
	if apiKey == "" {
		return nil
	}
	return &Credential{
		APIKey: apiKey,
	}
}
