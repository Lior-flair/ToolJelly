package api

import (
	"archive/zip"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

const (
	maxZIPFiles       = 100000
	maxZIPExtractSize = int64(4 << 30)
)

//go:embed runtime/*
var embeddedRuntime embed.FS

type localBuildReporter func(stage, status, message string)

type nodeRuntime struct {
	nodePath string
	npmPath  string
	portable bool
}

func prepareLocalArtifacts(session *uploadSession, report localBuildReporter) ([]stagedArtifact, error) {
	var archive stagedArtifact
	for _, artifact := range session.Files {
		if strings.EqualFold(filepath.Ext(artifact.RelativePath), ".zip") {
			archive = artifact
			break
		}
	}
	if archive.LocalPath == "" {
		return session.Files, nil
	}

	sourceDir := filepath.Join(session.Directory, "local-source")
	report("unzip", "running", fmt.Sprintf("Extracting %s (%.2f MB) in the isolated local workspace", archive.RelativePath, float64(archive.Size)/(1024*1024)))
	if err := extractZIPSecurely(archive.LocalPath, sourceDir); err != nil {
		return nil, fmt.Errorf("local ZIP extraction failed: %w", err)
	}
	report("unzip", "done", "ZIP extraction and path traversal safety checks completed")

	projectDir, packageJSON, err := findProjectRoot(sourceDir)
	if err != nil {
		return nil, err
	}
	report("prepare", "done", fmt.Sprintf("Project root detected: %s", filepath.Base(projectDir)))
	outputDir := projectDir
	if packageJSON != "" {
		report("build", "running", fmt.Sprintf("package.json detected at %s; inspecting Node.js runtime", filepath.Base(projectDir)))
		node, err := prepareNodeRuntime(session.Directory)
		if err != nil {
			return nil, err
		}
		origin := "system Node.js"
		if node.portable {
			origin = "temporary portable Node.js"
		}
		version, _ := runCommand(projectDir, isolatedBuildEnvironment(session.Directory, nil), node.nodePath, "--version")
		report("build", "running", fmt.Sprintf("Using %s %s", origin, strings.TrimSpace(version)))

		env := isolatedBuildEnvironment(session.Directory, node)
		installArgs := []string{"install", "--no-audit", "--no-fund"}
		useCleanInstall := hasUsableNPMLock(projectDir)
		if useCleanInstall {
			installArgs[0] = "ci"
		}
		report("build", "running", fmt.Sprintf("Starting npm %s in the isolated dependency cache", installArgs[0]))
		installOutput, installErr := runNPM(projectDir, env, node, installArgs...)
		if installErr != nil {
			if useCleanInstall && isNPMLockUsageError(installOutput) {
				report("build", "running", "package-lock.json is unusable or out of sync; falling back to temporary npm install")
				fallbackOutput, fallbackErr := runNPM(projectDir, env, node, "install", "--no-audit", "--no-fund")
				if fallbackErr != nil {
					return nil, fmt.Errorf("local npm dependency installation failed after npm ci fallback: %w\n%s\n%s", fallbackErr, installOutput, fallbackOutput)
				}
				installOutput = fallbackOutput
			} else {
				return nil, fmt.Errorf("local npm dependency installation failed: %w\n%s", installErr, installOutput)
			}
		}
		if summary := commandOutputSummary(installOutput); summary != "" {
			report("build", "running", "npm dependency output:\n"+summary)
		}
		report("build", "running", fmt.Sprintf("npm %s completed; starting npm run build", installArgs[0]))
		buildOutput, buildErr := runNPM(projectDir, env, node, "run", "build")
		if buildErr != nil {
			return nil, fmt.Errorf("local npm build failed: %w\n%s", buildErr, buildOutput)
		}
		if summary := commandOutputSummary(buildOutput); summary != "" {
			report("build", "running", "npm build output:\n"+summary)
		}
		outputDir, err = detectBuildOutput(projectDir)
		if err != nil {
			return nil, err
		}
		report("build", "done", fmt.Sprintf("Local npm build completed; output directory detected: %s", filepath.Base(outputDir)))
	} else {
		report("build", "done", "No package.json found; ZIP is treated as pre-built static artifacts")
	}
	artifacts, err := collectLocalArtifacts(outputDir)
	if err == nil {
		var total int64
		for _, artifact := range artifacts {
			total += artifact.Size
		}
		report("prepare", "done", fmt.Sprintf("Collected %d publishable files (%.2f MB)", len(artifacts), float64(total)/(1024*1024)))
	}
	return artifacts, err
}

func commandOutputSummary(output string) string {
	lines := strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n")
	meaningful := make([]string, 0, len(lines))
	for _, line := range lines {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			meaningful = append(meaningful, trimmed)
		}
	}
	if len(meaningful) > 8 {
		meaningful = meaningful[len(meaningful)-8:]
	}
	summary := strings.Join(meaningful, "\n")
	if len(summary) > 1600 {
		summary = summary[len(summary)-1600:]
	}
	return summary
}

func hasUsableNPMLock(projectDir string) bool {
	for _, name := range []string{"package-lock.json", "npm-shrinkwrap.json"} {
		content, err := os.ReadFile(filepath.Join(projectDir, name))
		if err != nil {
			continue
		}
		var metadata struct {
			LockfileVersion int `json:"lockfileVersion"`
		}
		if json.Unmarshal(content, &metadata) == nil && metadata.LockfileVersion >= 1 {
			return true
		}
	}
	return false
}

func isNPMLockUsageError(output string) bool {
	lower := strings.ToLower(output)
	return strings.Contains(lower, "npm error code eusage") ||
		strings.Contains(lower, "npm ci") && (strings.Contains(lower, "lock file") ||
			strings.Contains(lower, "package-lock") ||
			strings.Contains(lower, "npm-shrinkwrap") ||
			strings.Contains(lower, "in sync"))
}

func prepareNodeRuntime(taskDir string) (*nodeRuntime, error) {
	if node, err := exec.LookPath("node"); err == nil {
		npmCLI := filepath.Join(filepath.Dir(node), "node_modules", "npm", "bin", "npm-cli.js")
		if _, npmErr := os.Stat(npmCLI); npmErr == nil {
			if _, versionErr := runCommand(taskDir, isolatedBuildEnvironment(taskDir, nil), node, "--version"); versionErr == nil {
				return &nodeRuntime{nodePath: node, npmPath: npmCLI}, nil
			}
		}
	}
	if runtime.GOOS != "windows" {
		return nil, errors.New("Node.js and npm were not found locally, and the embedded portable runtime is Windows-only")
	}
	runtimeZIP, err := embeddedRuntime.ReadFile("runtime/node-win-x64.zip")
	if err != nil {
		return nil, errors.New("Node.js and npm were not found locally, and the portable Node.js runtime was not packaged into this executable")
	}
	zipPath := filepath.Join(taskDir, "portable-node.zip")
	if err := os.WriteFile(zipPath, runtimeZIP, 0600); err != nil {
		return nil, fmt.Errorf("release portable Node.js: %w", err)
	}
	runtimeDir := filepath.Join(taskDir, "runtime", "node")
	if err := extractZIPSecurely(zipPath, runtimeDir); err != nil {
		return nil, fmt.Errorf("extract portable Node.js: %w", err)
	}
	_ = os.Remove(zipPath)
	var nodePath, npmPath string
	_ = filepath.WalkDir(runtimeDir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return nil
		}
		switch strings.ToLower(entry.Name()) {
		case "node.exe":
			if nodePath == "" {
				nodePath = path
			}
		case "npm-cli.js":
			if npmPath == "" {
				npmPath = path
			}
		}
		return nil
	})
	if nodePath == "" || npmPath == "" {
		return nil, errors.New("portable Node.js package is incomplete")
	}
	return &nodeRuntime{nodePath: nodePath, npmPath: npmPath, portable: true}, nil
}

func isolatedBuildEnvironment(taskDir string, node *nodeRuntime) []string {
	cache := filepath.Join(taskDir, "npm-cache")
	prefix := filepath.Join(taskDir, "npm-prefix")
	temp := filepath.Join(taskDir, "process-temp")
	_ = os.MkdirAll(cache, 0700)
	_ = os.MkdirAll(prefix, 0700)
	_ = os.MkdirAll(temp, 0700)
	env := append([]string{}, os.Environ()...)
	env = append(env,
		"npm_config_cache="+cache,
		"npm_config_prefix="+prefix,
		"TEMP="+temp,
		"TMP="+temp,
		"NO_UPDATE_NOTIFIER=1",
	)
	if node != nil && node.portable {
		env = append(env, "PATH="+filepath.Dir(node.nodePath)+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	return env
}

func runNPM(directory string, env []string, node *nodeRuntime, args ...string) (string, error) {
	if strings.HasSuffix(strings.ToLower(node.npmPath), ".js") {
		return runCommand(directory, env, node.nodePath, append([]string{node.npmPath}, args...)...)
	}
	if runtime.GOOS == "windows" && strings.HasSuffix(strings.ToLower(node.npmPath), ".cmd") {
		commandArgs := append([]string{"/d", "/s", "/c", node.npmPath}, args...)
		return runCommand(directory, env, "cmd.exe", commandArgs...)
	}
	return runCommand(directory, env, node.npmPath, args...)
}

func runCommand(directory string, env []string, name string, args ...string) (string, error) {
	command := exec.Command(name, args...)
	command.Dir = directory
	command.Env = env
	configureHiddenProcess(command)
	output, err := command.CombinedOutput()
	return string(output), err
}

func extractZIPSecurely(archivePath, destination string) error {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer reader.Close()
	if len(reader.File) > maxZIPFiles {
		return fmt.Errorf("ZIP contains too many files (%d)", len(reader.File))
	}
	if err := os.MkdirAll(destination, 0700); err != nil {
		return err
	}
	var extracted int64
	cleanRoot := filepath.Clean(destination) + string(os.PathSeparator)
	for _, file := range reader.File {
		extracted += int64(file.UncompressedSize64)
		if extracted > maxZIPExtractSize {
			return errors.New("ZIP extracted size exceeds 4 GiB")
		}
		target := filepath.Join(destination, filepath.FromSlash(file.Name))
		relative, err := filepath.Rel(destination, target)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(os.PathSeparator)) || filepath.IsAbs(file.Name) {
			return fmt.Errorf("unsafe ZIP path %q", file.Name)
		}
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0700); err != nil {
				return err
			}
			continue
		}
		if !strings.HasPrefix(filepath.Clean(target), cleanRoot) {
			return fmt.Errorf("unsafe ZIP path %q", file.Name)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return err
		}
		source, err := file.Open()
		if err != nil {
			return err
		}
		targetFile, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
		if err != nil {
			source.Close()
			return err
		}
		_, copyErr := io.Copy(targetFile, io.LimitReader(source, int64(file.UncompressedSize64)+1))
		closeErr := targetFile.Close()
		source.Close()
		if copyErr != nil || closeErr != nil {
			return errors.New("could not extract ZIP entry")
		}
	}
	return nil
}

func findProjectRoot(sourceDir string) (string, string, error) {
	var packages []string
	var indexes []string
	err := filepath.WalkDir(sourceDir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() && entry.Name() == "node_modules" {
			return filepath.SkipDir
		}
		if entry.IsDir() {
			return nil
		}
		switch strings.ToLower(entry.Name()) {
		case "package.json":
			packages = append(packages, path)
		case "index.html":
			indexes = append(indexes, path)
		}
		return nil
	})
	if err != nil {
		return "", "", err
	}
	sort.Strings(packages)
	sort.Strings(indexes)
	if len(packages) > 0 {
		return filepath.Dir(packages[0]), packages[0], nil
	}
	if len(indexes) > 0 {
		return filepath.Dir(indexes[0]), "", nil
	}
	return sourceDir, "", nil
}

func detectBuildOutput(projectDir string) (string, error) {
	for _, candidate := range []string{"dist", "build", "out", filepath.Join(".output", "public")} {
		output := filepath.Join(projectDir, candidate)
		if info, err := os.Stat(output); err == nil && info.IsDir() {
			return output, nil
		}
	}
	return "", errors.New("build completed but no output directory was found (checked dist, build, out, .output/public)")
}

func collectLocalArtifacts(root string) ([]stagedArtifact, error) {
	var artifacts []stagedArtifact
	err := filepath.WalkDir(root, func(filePath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(root, filePath)
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		artifacts = append(artifacts, stagedArtifact{
			RelativePath: filepath.ToSlash(relative),
			LocalPath:    filePath,
			Size:         info.Size(),
		})
		return nil
	})
	return artifacts, err
}
