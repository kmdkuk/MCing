package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/kmdkuk/mcing/pkg/config"
	"github.com/kmdkuk/mcing/pkg/constants"
)

func subMain(cfg Config) error {
	// Read the configuration before copying it, so that the recorded hash never describes
	// newer files than those copied.
	configData, err := readConfigDir(constants.ConfigPath)
	if err != nil {
		return err
	}

	if err := copyFiles(cfg); err != nil {
		return err
	}

	if err := buildSaveLazymcConfig(cfg); err != nil {
		return err
	}

	// The hash only reports whether a restart is required, so failing to record it must not stop the server.
	if err := writeConfigHash(constants.InitTerminationMessagePath, configData); err != nil {
		fmt.Fprintf(os.Stderr, "failed to record the configuration hash: %v\n", err)
	}
	return nil
}

// readConfigDir reads the files of a mounted ConfigMap into a map keyed by file name.
// Kubernetes stores the files in hidden directories whose names start with "..", so those are skipped.
func readConfigDir(dir string) (map[string]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	data := make(map[string]string, len(entries))
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "..") {
			continue
		}
		p := filepath.Join(dir, e.Name())
		info, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		if info.IsDir() {
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		data[e.Name()] = string(b)
	}
	return data, nil
}

// writeConfigHash writes the hash of the copied configuration to the termination message of mcing-init.
// The controller compares it with the current configuration to tell whether a restart is required.
func writeConfigHash(path string, data map[string]string) error {
	//nolint:gosec // G306: the termination message is not secret, and the kubelet reads it
	return os.WriteFile(path, []byte(config.HashConfigData(data)), 0o644)
}

func isFileExists(filename string) bool {
	_, err := os.Stat(filename)
	return err == nil
}

func copyFile(from, to string) error {
	b, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	//nolint:gosec // G703: to is always built from constants.*Path, never from user input
	return os.WriteFile(to, b, 0o600)
}

func copyFileWithExist(from, to string) error {
	if isFileExists(from) {
		return copyFile(from, to)
	}
	return nil
}

func copyExecutable(from, to string) error {
	b, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, b, 0o700) //nolint:gosec // 0o700 is required to write executable files.
}

// copyEntry is a file that copyFiles copies on start.
type copyEntry struct {
	from  string
	to    string
	needs bool
	isBin bool
}

// copyFileList returns the files that copyFiles copies, except server.properties.
func copyFileList(cfg Config) []copyEntry {
	return []copyEntry{
		{
			needs: true,
			isBin: false,
			from:  filepath.Join(constants.ConfigPath, constants.BanIPName),
			to:    constants.BanIPPath,
		},
		{
			needs: true,
			isBin: false,
			from:  filepath.Join(constants.ConfigPath, constants.BanPlayerName),
			to:    constants.BanPlayerPath,
		},
		{
			needs: true,
			isBin: false,
			from:  filepath.Join(constants.ConfigPath, constants.OpsName),
			to:    constants.OpsPath,
		},
		{
			needs: true,
			isBin: false,
			from:  filepath.Join(constants.ConfigPath, constants.WhiteListName),
			to:    constants.WhiteListPath,
		},
		{
			needs: cfg.EnableLazyMC,
			isBin: true,
			from:  filepath.Join(constants.LazymcInitPath, constants.LazymcBinName),
			to:    filepath.Join(constants.LazymcPath, constants.LazymcBinName),
		},
		{
			needs: cfg.EnableLazyMC,
			isBin: false,
			from:  filepath.Join(constants.LazymcInitPath, constants.LazymcLicenseName),
			to:    filepath.Join(constants.LazymcPath, constants.LazymcLicenseName),
		},
	}
}

func copyFiles(cfg Config) error {
	serverPropsPath := filepath.Join(constants.ConfigPath, constants.ServerPropsName)
	if err := os.Remove(constants.ServerPropsPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := copyFile(serverPropsPath, constants.ServerPropsPath); err != nil {
		return err
	}

	for _, v := range copyFileList(cfg) {
		if !v.needs {
			continue
		}
		if v.isBin {
			if err := copyExecutable(v.from, v.to); err != nil {
				return err
			}
			continue
		}
		if err := copyFileWithExist(v.from, v.to); err != nil {
			return err
		}
	}
	return nil
}

func buildSaveLazymcConfig(cfg Config) (err error) {
	if !cfg.EnableLazyMC {
		return nil
	}
	lazymcConfigPath := filepath.Join(constants.ConfigPath, constants.LazymcConfigName)
	to := filepath.Join(constants.LazymcPath, constants.LazymcConfigName)
	if isFileExists(lazymcConfigPath) {
		if err = copyFile(lazymcConfigPath, to); err != nil {
			return err
		}
	}

	rconPassword := os.Getenv("RCON_PASSWORD")
	if rconPassword == "" {
		return errors.New("required RCON_PASSWORD")
	}

	re := regexp.MustCompile("^password = .*$")
	replacement := "password = \"" + rconPassword + "\""

	file, err := os.Open(to)
	if err != nil {
		return err
	}
	defer func() {
		closeErr := file.Close()
		if closeErr != nil && !errors.Is(closeErr, os.ErrClosed) && err == nil {
			err = closeErr
		}
	}()

	var lines []string
	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		line := scanner.Text()

		if re.MatchString(line) {
			line = replacement
		}
		lines = append(lines, line)
	}

	if err = scanner.Err(); err != nil {
		return err
	}

	if err = file.Close(); err != nil {
		return err
	}

	output := strings.Join(lines, "\n")
	//nolint:gosec // G703: to is always built from constants.*Path, never from user input
	err = os.WriteFile(to, []byte(output), 0o600)
	if err != nil {
		return err
	}

	return nil
}
