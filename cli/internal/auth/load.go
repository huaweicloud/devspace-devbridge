/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

package auth

import (
	"os"
	"strings"
)

func loadFromEnv() *Credential {
	apiKey := strings.TrimSpace(os.Getenv(envHWAPIKey))
	if apiKey == "" {
		return nil
	}
	return &Credential{
		APIKey: apiKey,
	}
}
