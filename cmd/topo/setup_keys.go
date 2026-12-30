package main

import (
	"fmt"
	"os"

	"github.com/arm/topo/internal/setupkeys"
	"github.com/arm/topo/internal/ssh"
	"github.com/spf13/cobra"
)

var (
	privateKeyPath string
	keyType        string
)

var setupKeysCmd = &cobra.Command{
	Use:   "setup-keys",
	Short: "Generate SSH keys for the target and install the public key on the target",
	Long: `Generate an SSH key pair locally and append the public key to ~/.ssh/authorized_keys on the target.

Topo updates the local SSH configuration to use the new key when connecting to the target.`,
	Args: cobra.ExactArgs(0),
	RunE: func(cmd *cobra.Command, args []string) error {
		cmd.SilenceUsage = true

		target, err := requireTarget(cmd)
		if err != nil {
			return err
		}

		sshDir, err := ssh.GetConfigDirectory()
		if err != nil {
			return err
		}

		if isLegacyDir, err := ssh.IsLegacyTopoConfigDirectory(sshDir); err != nil {
			return err
		} else if isLegacyDir {
			return fmt.Errorf("legacy topo ssh config entries found; downgrade to Topo 13.0.0 (https://github.com/arm/topo/blob/v13.0.0/docs/introduction/install.mdx#install-a-specific-version-or-use-a-custom-directory) or below and run 'topo migrate-ssh' to migrate to the new single-file format")
		}

		dest := ssh.NewDestination(target.value)
		user, err := ssh.GetUserFromConfig(dest)
		if err != nil {
			return fmt.Errorf("%w; note: a per user ssh config entry should be created when setting up keys", err)
		}

		dest.User = user
		targetSlug := dest.Slugify()
		if privateKeyPath == "" {
			privateKeyPath, err = setupkeys.GetDefaultPrivateKeyPath(sshDir, targetSlug)
			if err != nil {
				return err
			}
		}

		parsedKeyType, err := setupkeys.ParseKeyType(keyType)
		if err != nil {
			return err
		}

		seq := setupkeys.NewKeySetup(dest, privateKeyPath, parsedKeyType)

		err = seq.Run(os.Stdout)
		if err != nil {
			return err
		}

		modifiers := []ssh.ConfigDirectiveModifier{
			ssh.NewEnsureConfigDirectivePath("IdentityFile", privateKeyPath),
			ssh.NewEnsureConfigDirective("IdentitiesOnly", "yes"),
			ssh.NewEnsureConfigDirective("User", dest.User),
		}

		return ssh.CreateOrModifyConfigFile(sshDir, dest, modifiers)
	},
}

func init() {
	addTargetFlag(setupKeysCmd)
	setupKeysCmd.Flags().StringVar(&privateKeyPath, "key-path", "", "path to store the generated key pair (default: ~/.ssh/id_ed25519_topo_<target>)")
	setupKeysCmd.Flags().StringVar(&keyType, "key-type", "ed25519", fmt.Sprintf("type of SSH key to generate: %s, %s", setupkeys.KeyTypeED25519, setupkeys.KeyTypeRSA))
	rootCmd.AddCommand(setupKeysCmd)
}
