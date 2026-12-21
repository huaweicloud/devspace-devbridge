/*
 * Copyright (c) Huawei Technologies Co., Ltd. 2026-2027. All rights reserved.
 */

// Package cmd implements the devbridge CLI command tree (auth, tunnel, port, connect).
package cmd

import (
	"fmt"
	"log/slog"
	"os"

	devbridge "github.com/huaweicloud/devspace-devbridge/go-sdk"
	"github.com/spf13/cobra"

	"huawei.com/devbridge/internal/auth"
	"huawei.com/devbridge/internal/config"
	"huawei.com/devbridge/internal/i18n"
)

var hcLoginAPIKey string

// newSDKClient resolves the API key from the CLI auth system and assembles an
// SDK client. The API key is resolved in the cmd layer so that the config
// package does not need to depend on the auth package (which would introduce
// an import cycle).
//
// It is a variable so tests can substitute a client pointing at a test server.
var newSDKClient = func() *devbridge.Devbridge {
	var apiKey string
	if cred := auth.ReadValidAPIKey(); cred != nil {
		apiKey = cred.APIKey
	}
	return config.NewClient(apiKey, version)
}

var authCmd = &cobra.Command{
	Use:   "auth",
	Short: i18n.T(i18n.Msg.Common.AuthCommands),
}

var loginCmd = &cobra.Command{
	Use:   "login",
	Short: i18n.T(i18n.Msg.Auth.LoginShort),
	Args:  cobra.NoArgs,
	RunE: runError(func(cmd *cobra.Command, args []string) error {
		loginKey, err := auth.ResolveLoginAPIKey(hcLoginAPIKey, auth.EnvAPIKey(), os.Stdin, auth.IsTerminal(os.Stdin))
		if err != nil {
			return err
		}
		if loginKey == "" {
			if cred := auth.ReadValidAPIKey(); cred != nil {
				if err := auth.VerifyAPIKey(cred.APIKey); err == nil {
					fmt.Println(i18n.T(i18n.Msg.Auth.LoginSuccess))
					return nil
				}
			}
		}
		cred, userInfo, err := auth.HCAuth(loginKey)
		if err != nil {
			return err
		}

		if err := auth.VerifyAPIKey(cred.APIKey); err != nil {
			return fmt.Errorf("%s: %w", i18n.T(i18n.Msg.Auth.LoginFailed), err)
		}
		if err := auth.StoreCredential(auth.CredentialName, &cred, userInfo); err != nil {
			return err
		}
		fmt.Println(i18n.T(i18n.Msg.Auth.LoginSuccess))
		return nil
	}),
}

var logoutCmd = &cobra.Command{
	Use:   "logout",
	Short: i18n.T(i18n.Msg.Auth.LogoutShort),
	Args:  cobra.NoArgs,
	RunE: runError(func(cmd *cobra.Command, args []string) error {
		if err := auth.DeleteCredential(auth.CredentialName); err != nil {
			slog.Warn("failed to delete credential", "err", err)
		}
		if err := config.DeleteDefaultTunnel(); err != nil {
			slog.Warn("failed to delete default tunnel", "err", err)
		}
		fmt.Println(i18n.T(i18n.Msg.Auth.LogoutSuccess))
		return nil
	}),
}

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: i18n.T(i18n.Msg.Auth.StatusShort),
	Args:  cobra.NoArgs,
	RunE: runError(func(cmd *cobra.Command, args []string) error {
		cred := auth.ReadValidAPIKey()
		if cred == nil {
			fmt.Println(i18n.T(i18n.Msg.Auth.NotLoggedIn))
			return nil
		}

		if err := auth.VerifyAPIKey(cred.APIKey); err != nil {
			fmt.Printf("%s: %v\n", i18n.T(i18n.Msg.Auth.NotLoggedIn), err)
			return nil
		}
		fmt.Println(i18n.T(i18n.Msg.Auth.LoggedInHuaweiCloud))
		_, userInfo, err := auth.LoadCredential(auth.CredentialName)
		if err == nil && userInfo != nil && userInfo.UserName != "" {
			fmt.Printf("%s:  %s\n", i18n.T(i18n.Msg.Auth.UserName), userInfo.UserName)
		}
		return nil
	}),
}

func init() {
	loginCmd.Flags().StringVar(&hcLoginAPIKey, "api-key", "", i18n.T(i18n.Msg.Auth.LoginAPIKeyFlag))

	authCmd.AddCommand(loginCmd, logoutCmd, statusCmd)
	RootCmd.AddCommand(authCmd)
}
