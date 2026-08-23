package api

import (
	"archive/zip"
	"bufio"
	"context"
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
	"sync"
	"time"
)

const (
	maxZIPFiles        = 100000
	maxZIPExtractSize  = int64(4 << 30)
	maxNPMCacheSize    = int64(2 << 30)
	targetNPMCacheSize = int64(1536 << 20)
)

//go:embed runtime/*
var embeddedRuntime embed.FS

type taskEvent struct {
	Type           string `json:"type"`
	Stage          string `json:"stage,omitempty"`
	Status         string `json:"status,omitempty"`
	Message        string `json:"message,omitempty"`
	Stream         string `json:"stream,omitempty"`
	Text           string `json:"text,omitempty"`
	Command        string `json:"command,omitempty"`
	Path           string `json:"path,omitempty"`
	Unit           string `json:"unit,omitempty"`
	Current        int64  `json:"current,omitempty"`
	Total          int64  `json:"total,omitempty"`
	LoadedBytes    int64  `json:"loadedBytes,omitempty"`
	TotalBytes     int64  `json:"totalBytes,omitempty"`
	ElapsedSeconds int64  `json:"elapsedSeconds,omitempty"`
	ExitCode       *int   `json:"exitCode,omitempty"`
}

type localBuildReporter func(taskEvent)

func reportStage(report localBuildReporter, stage, status, message string) {
	report(taskEvent{Type: "stage", Stage: stage, Status: status, Message: message})
}

type nodeRuntime struct {
	nodePath string
	npmPath  string
	portable bool
}

func prepareLocalArtifacts(ctx context.Context, session *uploadSession, buildMode string, report localBuildReporter) ([]stagedArtifact, error) {
	if buildMode == "" {
		buildMode = "auto"
	}
	if buildMode != "auto" && buildMode != "source" && buildMode != "prebuilt" {
		return nil, fmt.Errorf("invalid local build mode %q", buildMode)
	}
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
	reportStage(report, "unzip", "running", fmt.Sprintf("正在安全解压 %s（%.2f MB）", archive.RelativePath, float64(archive.Size)/(1024*1024)))
	if err := extractZIPSecurelyWithProgress(archive.LocalPath, sourceDir, func(current, total, loaded, totalBytes int64, path string) {
		report(taskEvent{Type: "progress", Stage: "unzip", Status: "running", Current: current, Total: total, Unit: "files", LoadedBytes: loaded, TotalBytes: totalBytes, Path: path})
	}); err != nil {
		return nil, fmt.Errorf("local ZIP extraction failed: %w", err)
	}
	reportStage(report, "unzip", "done", "ZIP 安全校验与解压完成")

	projectDir, packageJSON, err := findProjectRoot(sourceDir)
	if err != nil {
		return nil, err
	}
	reportStage(report, "prepare", "done", fmt.Sprintf("已识别项目根目录：%s", filepath.Base(projectDir)))
	outputDir := projectDir
	if buildMode == "prebuilt" {
		outputDir, err = detectPrebuiltOutput(projectDir)
		if err != nil {
			return nil, err
		}
		reportStage(report, "build", "done", fmt.Sprintf("已跳过依赖安装和构建，直接发布：%s", filepath.Base(outputDir)))
	} else if packageJSON != "" {
		reportStage(report, "build", "running", fmt.Sprintf("已发现 package.json，正在检查 Node.js：%s", filepath.Base(projectDir)))
		node, err := prepareNodeRuntime(session.Directory)
		if err != nil {
			return nil, err
		}
		origin := "system Node.js"
		if node.portable {
			origin = "temporary portable Node.js"
		}
		version, _ := runCommand(projectDir, isolatedBuildEnvironment(session.Directory, nil), node.nodePath, "--version")
		reportStage(report, "build", "running", fmt.Sprintf("使用 %s %s", origin, strings.TrimSpace(version)))

		env := isolatedBuildEnvironment(session.Directory, node)
		if cache, cacheErr := maintainNPMCache(persistentNPMCache(session.Directory)); cacheErr == nil && cache.PrunedBytes > 0 {
			reportStage(report, "build", "running", fmt.Sprintf("npm 缓存已清理 %.2f MB，当前 %.2f MB", float64(cache.PrunedBytes)/(1024*1024), float64(cache.SizeBytes)/(1024*1024)))
		}
		installArgs := []string{"install", "--no-audit", "--no-fund"}
		useCleanInstall := hasUsableNPMLock(projectDir)
		if useCleanInstall {
			installArgs[0] = "ci"
		}
		reportStage(report, "build", "running", fmt.Sprintf("开始执行 npm %s", installArgs[0]))
		installOutput, installErr := runNPMStreaming(ctx, projectDir, env, node, report, installArgs...)
		if installErr != nil {
			if useCleanInstall && isNPMLockUsageError(installOutput) {
				reportStage(report, "build", "running", "package-lock.json 不可用或不同步，改用 npm install")
				fallbackOutput, fallbackErr := runNPMStreaming(ctx, projectDir, env, node, report, "install", "--no-audit", "--no-fund")
				if fallbackErr != nil {
					return nil, fmt.Errorf("local npm dependency installation failed after npm ci fallback: %w\n%s\n%s", fallbackErr, installOutput, fallbackOutput)
				}
				installOutput = fallbackOutput
			} else {
				return nil, fmt.Errorf("local npm dependency installation failed: %w\n%s", installErr, installOutput)
			}
		}
		reportStage(report, "build", "running", fmt.Sprintf("npm %s 已完成，开始执行 npm run build", installArgs[0]))
		buildOutput, buildErr := runNPMStreaming(ctx, projectDir, env, node, report, "run", "build")
		if buildErr != nil {
			return nil, fmt.Errorf("local npm build failed: %w\n%s", buildErr, buildOutput)
		}
		outputDir, err = detectBuildOutput(projectDir)
		if err != nil {
			return nil, err
		}
		reportStage(report, "build", "done", fmt.Sprintf("本机构建完成，产物目录：%s", filepath.Base(outputDir)))
	} else {
		reportStage(report, "build", "done", "未发现 package.json，按已构建静态产物处理")
	}
	artifacts, err := collectLocalArtifacts(outputDir)
	if err == nil {
		var total int64
		for _, artifact := range artifacts {
			total += artifact.Size
		}
		reportStage(report, "prepare", "done", fmt.Sprintf("已收集 %d 个发布文件（%.2f MB）", len(artifacts), float64(total)/(1024*1024)))
	}
	return artifacts, err
}

func detectPrebuiltOutput(projectDir string) (string, error) {
	if output, err := detectBuildOutput(projectDir); err == nil {
		return output, nil
	}
	if info, err := os.Stat(filepath.Join(projectDir, "index.html")); err == nil && !info.IsDir() {
		return projectDir, nil
	}
	return "", errors.New("直接发布模式未找到 dist、build、out、.output/public 或根目录 index.html")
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
	cache := persistentNPMCache(taskDir)
	prefix := filepath.Join(taskDir, "npm-prefix")
	temp := filepath.Join(taskDir, "process-temp")
	_ = os.MkdirAll(cache, 0700)
	_ = os.MkdirAll(prefix, 0700)
	_ = os.MkdirAll(temp, 0700)
	env := append([]string{}, os.Environ()...)
	env = append(env,
		"npm_config_cache="+cache,
		"npm_config_prefix="+prefix,
		"npm_config_prefer_offline=true",
		"TEMP="+temp,
		"TMP="+temp,
		"NO_UPDATE_NOTIFIER=1",
	)
	if node != nil && node.portable {
		env = append(env, "PATH="+filepath.Dir(node.nodePath)+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	return env
}

func persistentNPMCache(taskDir string) string {
	if configured := strings.TrimSpace(os.Getenv("ZDS_NPM_CACHE")); configured != "" {
		if err := os.MkdirAll(configured, 0700); err == nil {
			return configured
		}
	}
	if root, err := os.UserCacheDir(); err == nil {
		cache := filepath.Join(root, "zero-devops-shell", "npm-cache")
		if err := os.MkdirAll(cache, 0700); err == nil {
			return cache
		}
	}
	cache := filepath.Join(taskDir, "npm-cache")
	_ = os.MkdirAll(cache, 0700)
	return cache
}

type npmCacheInfo struct {
	Path        string `json:"path"`
	SizeBytes   int64  `json:"sizeBytes"`
	FileCount   int64  `json:"fileCount"`
	PrunedBytes int64  `json:"prunedBytes,omitempty"`
}

type cacheFile struct {
	path     string
	size     int64
	modified time.Time
}

func inspectNPMCache(cachePath string) (npmCacheInfo, []cacheFile, error) {
	info := npmCacheInfo{Path: cachePath}
	files := make([]cacheFile, 0)
	err := filepath.WalkDir(cachePath, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		stat, err := entry.Info()
		if err != nil {
			return err
		}
		info.SizeBytes += stat.Size()
		info.FileCount++
		files = append(files, cacheFile{path: path, size: stat.Size(), modified: stat.ModTime()})
		return nil
	})
	if os.IsNotExist(err) {
		return info, files, nil
	}
	return info, files, err
}

func maintainNPMCache(cachePath string) (npmCacheInfo, error) {
	info, files, err := inspectNPMCache(cachePath)
	if err != nil || info.SizeBytes <= maxNPMCacheSize {
		return info, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].modified.Before(files[j].modified) })
	for _, file := range files {
		if info.SizeBytes <= targetNPMCacheSize {
			break
		}
		if os.Remove(file.path) == nil {
			info.SizeBytes -= file.size
			info.FileCount--
			info.PrunedBytes += file.size
		}
	}
	return info, nil
}

func clearNPMCache(cachePath string) error {
	if strings.TrimSpace(cachePath) == "" || filepath.Clean(cachePath) == filepath.VolumeName(cachePath)+string(os.PathSeparator) {
		return errors.New("unsafe npm cache path")
	}
	if err := os.RemoveAll(cachePath); err != nil {
		return err
	}
	return os.MkdirAll(cachePath, 0700)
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

func runNPMStreaming(ctx context.Context, directory string, env []string, node *nodeRuntime, report localBuildReporter, args ...string) (string, error) {
	display := "npm " + strings.Join(args, " ")
	if strings.HasSuffix(strings.ToLower(node.npmPath), ".js") {
		return runCommandStreaming(ctx, directory, env, report, display, node.nodePath, append([]string{node.npmPath}, args...)...)
	}
	if runtime.GOOS == "windows" && strings.HasSuffix(strings.ToLower(node.npmPath), ".cmd") {
		commandArgs := append([]string{"/d", "/s", "/c", node.npmPath}, args...)
		return runCommandStreaming(ctx, directory, env, report, display, "cmd.exe", commandArgs...)
	}
	return runCommandStreaming(ctx, directory, env, report, display, node.npmPath, args...)
}

type commandLine struct {
	stream string
	text   string
}

var commandHeartbeatInterval = 5 * time.Second

func runCommandStreaming(ctx context.Context, directory string, env []string, report localBuildReporter, display, name string, args ...string) (string, error) {
	command := exec.CommandContext(ctx, name, args...)
	command.Dir = directory
	command.Env = env
	configureHiddenProcess(command)
	configureProcessCancellation(command)
	stdout, err := command.StdoutPipe()
	if err != nil {
		return "", err
	}
	stderr, err := command.StderrPipe()
	if err != nil {
		return "", err
	}
	started := time.Now()
	report(taskEvent{Type: "command_start", Stage: "build", Status: "running", Command: display, Path: filepath.Base(directory)})
	if err := command.Start(); err != nil {
		exitCode := -1
		report(taskEvent{Type: "command_exit", Stage: "build", Status: "error", Command: display, ExitCode: &exitCode, Message: err.Error()})
		return "", err
	}

	lines := make(chan commandLine, 64)
	var readers sync.WaitGroup
	readers.Add(2)
	read := func(stream string, source io.Reader) {
		defer readers.Done()
		scanner := bufio.NewScanner(source)
		scanner.Buffer(make([]byte, 64*1024), 1024*1024)
		for scanner.Scan() {
			lines <- commandLine{stream: stream, text: scanner.Text()}
		}
		if scanErr := scanner.Err(); scanErr != nil {
			lines <- commandLine{stream: "system", text: "读取命令输出失败：" + scanErr.Error()}
		}
	}
	go read("stdout", stdout)
	go read("stderr", stderr)
	go func() {
		readers.Wait()
		close(lines)
	}()
	waitResult := make(chan error, 1)
	go func() { waitResult <- command.Wait() }()

	const maxCapturedOutput = 1024 * 1024
	var captured strings.Builder
	appendCaptured := func(line string) {
		if captured.Len()+len(line)+1 > maxCapturedOutput {
			return
		}
		captured.WriteString(line)
		captured.WriteByte('\n')
	}
	heartbeat := time.NewTicker(commandHeartbeatInterval)
	defer heartbeat.Stop()
	lastOutput := time.Now()
	var commandErr error
	for lines != nil || waitResult != nil {
		select {
		case line, open := <-lines:
			if !open {
				lines = nil
				continue
			}
			lastOutput = time.Now()
			appendCaptured(line.text)
			report(taskEvent{Type: "command_output", Stage: "build", Status: "running", Stream: line.stream, Text: line.text, ElapsedSeconds: int64(time.Since(started).Seconds())})
		case waitErr := <-waitResult:
			waitResult = nil
			commandErr = waitErr
		case <-heartbeat.C:
			if time.Since(lastOutput) >= commandHeartbeatInterval {
				report(taskEvent{Type: "heartbeat", Stage: "build", Status: "running", Message: "命令仍在运行，等待新的输出", ElapsedSeconds: int64(time.Since(started).Seconds())})
			}
		}
	}
	exitCode := 0
	status := "done"
	if commandErr != nil {
		status = "error"
		exitCode = -1
		if command.ProcessState != nil {
			exitCode = command.ProcessState.ExitCode()
		}
	}
	report(taskEvent{Type: "command_exit", Stage: "build", Status: status, Command: display, ExitCode: &exitCode, ElapsedSeconds: int64(time.Since(started).Seconds())})
	return captured.String(), commandErr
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
	return extractZIPSecurelyWithProgress(archivePath, destination, nil)
}

func extractZIPSecurelyWithProgress(archivePath, destination string, progress func(current, total, loaded, totalBytes int64, path string)) error {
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
	var totalBytes, totalFiles int64
	for _, file := range reader.File {
		totalBytes += int64(file.UncompressedSize64)
		if !file.FileInfo().IsDir() {
			totalFiles++
		}
		if totalBytes > maxZIPExtractSize {
			return errors.New("ZIP extracted size exceeds 4 GiB")
		}
	}
	var loaded int64
	lastProgress := time.Time{}
	cleanRoot := filepath.Clean(destination) + string(os.PathSeparator)
	var completedFiles int64
	for _, file := range reader.File {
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
		limited := io.LimitReader(source, int64(file.UncompressedSize64)+1)
		buffer := make([]byte, 128*1024)
		var copyErr error
		for {
			written, readErr := limited.Read(buffer)
			if written > 0 {
				actual, writeErr := targetFile.Write(buffer[:written])
				loaded += int64(actual)
				if writeErr != nil || actual != written {
					copyErr = io.ErrShortWrite
					break
				}
				if progress != nil && time.Since(lastProgress) >= 150*time.Millisecond {
					progress(completedFiles, totalFiles, loaded, totalBytes, filepath.ToSlash(file.Name))
					lastProgress = time.Now()
				}
			}
			if readErr == io.EOF {
				break
			}
			if readErr != nil {
				copyErr = readErr
				break
			}
		}
		closeErr := targetFile.Close()
		source.Close()
		if copyErr != nil || closeErr != nil {
			return errors.New("could not extract ZIP entry")
		}
		if progress != nil {
			completedFiles++
			progress(completedFiles, totalFiles, loaded, totalBytes, filepath.ToSlash(file.Name))
			lastProgress = time.Now()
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
