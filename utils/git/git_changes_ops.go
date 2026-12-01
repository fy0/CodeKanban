package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

func StagePaths(ctx context.Context, root string, paths []string, all bool) error {
	if !all {
		var err error
		paths, err = normalizeChangePaths(paths)
		if err != nil {
			return err
		}
	}
	repo, engine, err := openChangesRepository(ctx, root)
	if err != nil {
		return err
	}
	defer repo.Close()
	defer InvalidateFileScans(repo.Path)
	if engine == EngineSystem {
		var args []string
		if all {
			args = []string{"add", "--all"}
		} else {
			args = append([]string{"--literal-pathspecs", "add", "--"}, paths...)
		}
		_, err := runSystemGit(ctx, repo.Path, OperationCommit, args...)
		return err
	}

	repo.lock.Lock()
	defer repo.lock.Unlock()
	if all {
		return repo.addAllUnlocked(repo.Path)
	}
	repository, err := repo.openWorktreeRepository(repo.Path)
	if err != nil {
		return err
	}
	defer repository.Close()
	if err := repo.ensureBuiltinWorktreeContentSafe(repository, repo.Path, OperationCommit); err != nil {
		return err
	}
	worktree, err := repository.Worktree()
	if err != nil {
		return err
	}
	for _, path := range paths {
		if _, err := worktree.Add(path); err != nil {
			return mapGoGitError(OperationCommit, err)
		}
	}
	return nil
}

func UnstagePaths(ctx context.Context, root string, paths []string, all bool) error {
	if !all {
		var err error
		paths, err = normalizeChangePaths(paths)
		if err != nil {
			return err
		}
	}
	repo, engine, err := openChangesRepository(ctx, root)
	if err != nil {
		return err
	}
	defer repo.Close()
	if engine != EngineSystem {
		return errors.New("unstaging requires system Git")
	}

	hasHead, err := changesHaveHEAD(ctx, repo.Path)
	if err != nil {
		return err
	}
	defer InvalidateFileScans(repo.Path)
	switch {
	case hasHead && all:
		_, err = runSystemGit(ctx, repo.Path, OperationCommit, "reset", "HEAD")
	case hasHead:
		args := append([]string{"--literal-pathspecs", "reset", "HEAD", "--"}, paths...)
		_, err = runSystemGit(ctx, repo.Path, OperationCommit, args...)
	default:
		if all {
			paths = []string{"."}
		}
		args := append([]string{"--literal-pathspecs", "rm", "--cached", "-r", "-f", "--ignore-unmatch", "--"}, paths...)
		_, err = runSystemGit(ctx, repo.Path, OperationCommit, args...)
	}
	return err
}

func DiscardPaths(ctx context.Context, root string, paths []string) error {
	paths, err := normalizeChangePaths(paths)
	if err != nil {
		return err
	}
	repo, engine, err := openChangesRepository(ctx, root)
	if err != nil {
		return err
	}
	defer repo.Close()
	if engine != EngineSystem {
		return errors.New("discarding changes requires system Git")
	}

	args := append([]string{"--literal-pathspecs", "--no-optional-locks", "status", "--porcelain=v1", "-z", "--untracked-files=normal", "--no-renames", "--"}, paths...)
	output, err := runSystemGitOutput(ctx, repo.Path, OperationCommit, args...)
	if err != nil {
		return err
	}
	hasHead, err := changesHaveHEAD(ctx, repo.Path)
	if err != nil {
		return err
	}
	headPaths := make(map[string]bool)
	if hasHead {
		args := append([]string{"--literal-pathspecs", "ls-tree", "-r", "-z", "--name-only", "HEAD", "--"}, paths...)
		files, err := runSystemGitOutput(ctx, repo.Path, OperationCommit, args...)
		if err != nil {
			return err
		}
		for _, path := range bytes.Split(files, []byte{0}) {
			headPaths[string(path)] = true
		}
	}

	var restore, remove, clean []string
	for _, record := range bytes.Split(output, []byte{0}) {
		if len(record) < 4 {
			continue
		}
		path := string(record[3:])
		switch {
		case headPaths[path]:
			restore = append(restore, path)
		case record[0] == '?' && record[1] == '?':
			clean = append(clean, path)
		default:
			remove = append(remove, path)
		}
	}

	defer InvalidateFileScans(repo.Path)
	if len(remove) > 0 {
		args := append([]string{"--literal-pathspecs", "rm", "-f", "--ignore-unmatch", "--"}, remove...)
		if _, err := runSystemGit(ctx, repo.Path, OperationCommit, args...); err != nil {
			return err
		}
	}
	if len(clean) > 0 {
		args := append([]string{"--literal-pathspecs", "clean", "-fd", "--"}, clean...)
		if _, err := runSystemGit(ctx, repo.Path, OperationCommit, args...); err != nil {
			return err
		}
	}
	if len(restore) > 0 {
		args := append([]string{"--literal-pathspecs", "checkout", "HEAD", "--"}, restore...)
		_, err = runSystemGit(ctx, repo.Path, OperationCommit, args...)
	}
	return err
}

func CommitScoped(ctx context.Context, root, message string, stageAll, noGpgSign bool) error {
	message = strings.TrimSpace(message)
	if message == "" {
		return errors.New("commit message is required")
	}
	repo, engine, err := openChangesRepository(ctx, root)
	if err != nil {
		return err
	}
	defer repo.Close()
	defer InvalidateFileScans(repo.Path)
	if engine != EngineSystem {
		if stageAll {
			return repo.CommitAll(repo.Path, message)
		}
		return repo.Commit(repo.Path, message)
	}
	if stageAll {
		if _, err := runSystemGit(ctx, repo.Path, OperationCommit, "add", "--all"); err != nil {
			return err
		}
	}
	args := []string{"commit"}
	if noGpgSign {
		args = append(args, "--no-gpg-sign")
	}
	if _, err := runSystemGit(ctx, repo.Path, OperationCommit, append(args, "-m", message)...); err != nil {
		return err
	}
	clearCapabilityCache()
	return nil
}

func openChangesRepository(ctx context.Context, root string) (*GitRepo, Engine, error) {
	repo, err := DetectRepositoryContext(ctx, root)
	if err != nil {
		return nil, EngineUnavailable, err
	}
	engine, err := repo.requireEngine(repo.Path, OperationCommit)
	if err != nil {
		repo.Close()
		return nil, EngineUnavailable, err
	}
	return repo, engine, nil
}

func normalizeChangePaths(paths []string) ([]string, error) {
	if len(paths) == 0 {
		return nil, errors.New("at least one path is required")
	}
	normalized := make([]string, 0, len(paths))
	for _, path := range paths {
		clean := normalizeGitRelativePath(path)
		if clean == "" || !filepath.IsLocal(filepath.FromSlash(clean)) {
			return nil, fmt.Errorf("invalid repository-relative path: %q", path)
		}
		for _, part := range strings.Split(clean, "/") {
			if strings.EqualFold(strings.TrimRight(part, " ."), ".git") {
				return nil, errors.New(".git paths are protected")
			}
		}
		normalized = append(normalized, clean)
	}
	return normalized, nil
}

func changesHaveHEAD(ctx context.Context, root string) (bool, error) {
	_, err := runSystemGit(ctx, root, OperationCommit, "rev-parse", "--verify", "--quiet", "HEAD")
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		return false, nil
	}
	return err == nil, err
}
