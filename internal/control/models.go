package control

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"brabble/internal/config"

	"github.com/spf13/cobra"
)

const modelURL = "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/"

var modelRegistry = []string{
	"ggml-large-v3-q5_0.bin",
	config.DefaultModel,
	"ggml-large-v3-turbo.bin",
	"ggml-medium-q5_1.bin",
	"ggml-small-q5_1.bin",
}

// modelDir returns the models directory from config state dir.
func modelDir(cfg *config.Config) string {
	return filepath.Join(cfg.Paths.StateDir, "models")
}

// NewModelsCmd wires up the models subcommands (list/download/set).
func NewModelsCmd(cfgPath *string) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "models",
		Short: "List/download/set whisper models",
	}
	cmd.AddCommand(newModelsListCmd(cfgPath))
	cmd.AddCommand(newModelsDownloadCmd(cfgPath))
	cmd.AddCommand(newModelsSetCmd(cfgPath))
	return cmd
}

func newModelsListCmd(cfgPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List known models and those present locally",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(*cfgPath)
			if err != nil {
				return err
			}
			mDir := modelDir(cfg)
			local := map[string]bool{}
			entries, err := os.ReadDir(mDir)
			if err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("read model dir: %w", err)
			}
			for _, e := range entries {
				if !e.IsDir() {
					local[e.Name()] = true
				}
			}
			for _, n := range modelRegistry {
				avail := ""
				if local[n] {
					avail = "(downloaded)"
				}
				fmt.Printf("- %s %s\n", n, avail)
			}
			return nil
		},
	}
}

func newModelsDownloadCmd(cfgPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "download <model>",
		Short: "Download a model from the registry",
		Args:  requiredArgument("model name"),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(*cfgPath)
			if err != nil {
				return err
			}
			name := args[0]
			if !slices.Contains(modelRegistry, name) {
				return fmt.Errorf("unknown model %q; run models list", name)
			}
			dest := filepath.Join(modelDir(cfg), name)
			fmt.Printf("downloading %s -> %s\n", name, dest)
			return downloadFile(cmd.Context(), modelURL+name, dest)
		},
	}
}

func newModelsSetCmd(cfgPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "set <model-name-or-path>",
		Short: "Set asr.model_path in config",
		Args:  requiredArgument("model name or path"),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.LoadFile(*cfgPath)
			if err != nil {
				return err
			}
			val := args[0]
			// if short name, resolve in model dir
			if !strings.Contains(val, "/") {
				val = filepath.Join(modelDir(cfg), val)
			}
			cfg.ASR.ModelPath = val
			if err := config.Save(cfg, cfg.Paths.ConfigPath); err != nil {
				return err
			}
			fmt.Printf("model set to %s\n", val)
			return nil
		},
	}
}
