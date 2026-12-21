package control

import (
	"fmt"
	"os"
	"path/filepath"

	"brabble/internal/config"

	"github.com/spf13/cobra"
)

// NewSetupCmd downloads the default model if missing.
func NewSetupCmd(cfgPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "setup",
		Short: "Download default whisper model if missing and set config",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.LoadFile(*cfgPath)
			if err != nil {
				return err
			}
			modelPath := os.ExpandEnv(filepath.Join(modelDir(cfg), config.DefaultModel))
			if _, err := os.Stat(modelPath); err == nil {
				fmt.Println("model already present at", modelPath)
			} else {
				fmt.Printf("downloading model to %s\n", modelPath)
				if err := downloadFile(cmd.Context(), modelURL+config.DefaultModel, modelPath); err != nil {
					return err
				}
				fmt.Println("model download complete")
			}
			cfg.ASR.ModelPath = modelPath
			if err := config.Save(cfg, cfg.Paths.ConfigPath); err != nil {
				return err
			}
			fmt.Println("config updated with model_path =", modelPath)
			printChecks(cfg)
			return nil
		},
	}
}
