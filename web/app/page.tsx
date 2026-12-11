"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { FormEvent } from "react";
import { api, bytes, countFiles, errorText } from "./api";
import type { Commit, Directory, FileNode, HistoryStatistics, Job, Repository, SavedRepository, TreeState } from "./api";
import { CommitStateCache } from "./commit-state-cache.mjs";
import { Button } from "../components/ui/button";
import Treemap, { nonImageTotals } from "./treemap";
import Timeline from "./timeline";
import RepositoryTree from "./repository-tree";
import RecentRepositories from "./recent-repositories";
import Statistics, { ChangeLegend, directoryLanguages, LanguageBreakdown } from "./statistics";

const pageSize = 25;
const commitCacheSize = 6;
const examples = ["octocat/Hello-World", "golang/example", "sindresorhus/slugify"];

type Selection = { directory: Directory } | { file: FileNode };
type AnalysisMode = "analyze" | "refresh" | "saved";

function restoreTrail(root: Directory, previous: Directory[]) {
  const trail = [root];
  for (const part of previous.slice(1)) {
    const match = trail.at(-1)?.directories?.find((child) => child.path === part.path);
    if (!match) break;
    trail.push(match);
  }
  return trail;
}

export default function Home() {
  const [input, setInput] = useState("");
  const [stage, setStage] = useState("");
  const [error, setError] = useState("");
  const [repo, setRepo] = useState<Repository | null>(null);
  const [recent, setRecent] = useState<SavedRepository[]>([]);
  const [recentError, setRecentError] = useState(false);
  const [commits, setCommits] = useState<Commit[]>([]);
  const [commitIndex, setCommitIndex] = useState(0);
  const [state, setState] = useState<TreeState | null>(null);
  const [stateError, setStateError] = useState("");
  const [pageError, setPageError] = useState("");
  const [historyStats, setHistoryStats] = useState<HistoryStatistics>();
  const [statsError, setStatsError] = useState("");
  const [playing, setPlaying] = useState(false);
  const [speed, setSpeed] = useState(1);
  const [showImages, setShowImages] = useState(true);
  const [view, setView] = useState<"treemap" | "tree">("treemap");
  const [trail, setTrail] = useState<Directory[]>([]);
  const [selection, setSelection] = useState<Selection | null>(null);
  const currentRequest = useRef<AbortController | null>(null);
  const mapHeading = useRef<HTMLHeadingElement>(null);
  const offset = Math.floor(commitIndex / pageSize) * pageSize;
  const analysisId = repo?.analysisId;
  const stateCache = useMemo(() => analysisId ? new CommitStateCache(
    (index, signal) => api<TreeState>(`/repositories/${analysisId}/state/${index}`, { signal }),
    commitCacheSize,
  ) : null, [analysisId]);

  useEffect(() => () => currentRequest.current?.abort(), []);
  useEffect(() => () => stateCache?.clear(), [stateCache]);

  useEffect(() => {
    const request = new AbortController();
    api<SavedRepository[]>("/repositories/recent", { signal: request.signal }).then((items) => {
      if (request.signal.aborted) return;
      setRecent(items);
      setRecentError(false);
    }).catch(() => {
      if (!request.signal.aborted) setRecentError(true);
    });
    return () => request.abort();
  }, [analysisId]);

  async function analyze(repository: string, mode: AnalysisMode = "analyze") {
    if (currentRequest.current) return;
    const request = new AbortController();
    currentRequest.current = request;
    setError("");
    const refresh = mode === "refresh";
    setPlaying(false);
    stateCache?.cancelExcept(commitIndex);
    if (!refresh) {
      setRepo(null);
      resetAnalysisView();
    }
    setStage(mode === "saved" ? "Opening saved analysis" : refresh ? "Checking for updates" : "Validating repository");
    const signal = request.signal;
    try {
      let job = await api<Job>("/repositories/analyze", {
        method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ repository, refresh, savedOnly: mode === "saved" }), signal,
      });
      let pollDelay = 100;
      while (job.status === "running") {
        setStage(job.stage);
        await new Promise((resolve) => setTimeout(resolve, pollDelay));
        job = await api<Job>("/jobs/" + job.jobId, { signal });
        pollDelay = Math.min(pollDelay * 2, 650);
      }
      if (!job.analysisId) throw new Error(job.error ?? "Analysis failed.");
      const result = await api<Repository>("/repositories/" + job.analysisId, { signal });
      if (!refresh || result.tip !== repo?.tip || result.branch !== repo?.branch) {
        resetAnalysisView();
        setCommitIndex(result.commitCount - 1);
      }
      setPageError("");
      setStateError("");
      setStatsError("");
      setRepo(result);
    } catch (error) {
      if (!signal.aborted) setError(refresh ? "Refresh failed. " + errorText(error) : errorText(error));
    } finally {
      if (!signal.aborted) setStage("");
      if (currentRequest.current === request) currentRequest.current = null;
    }
  }

  function resetAnalysisView() {
    setState(null);
    setCommits([]);
    setPageError("");
    setStateError("");
    setHistoryStats(undefined);
    setStatsError("");
    setTrail([]);
    setSelection(null);
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    void analyze(input);
  }

  useEffect(() => {
    if (!repo) return;
    const request = new AbortController();
    api<HistoryStatistics>("/repositories/" + repo.analysisId + "/statistics", { signal: request.signal })
      .then((data) => { if (!request.signal.aborted) setHistoryStats(data); })
      .catch((error) => { if (!request.signal.aborted) setStatsError(errorText(error)); });
    return () => request.abort();
  }, [repo]);

  useEffect(() => {
    if (!repo) return;
    const request = new AbortController();
    const timer = window.setTimeout(() => {
      api<{ commits: Commit[] }>("/repositories/" + repo.analysisId +
        "/commits?offset=" + offset + "&limit=" + pageSize, { signal: request.signal })
        .then((data) => { if (!request.signal.aborted) setCommits(data.commits); })
        .catch((error) => { if (!request.signal.aborted) setPageError(errorText(error)); });
    }, 80);
    return () => { window.clearTimeout(timer); request.abort(); };
  }, [repo, offset]);

  useEffect(() => {
    if (!repo || !stateCache) return;
    const cache = stateCache;
    const last = commitIndex === repo.commitCount - 1;
    let active = true;
    cache.cancelExcept(commitIndex);
    function display(data: TreeState) {
      setState(data);
      setTrail((previous) => restoreTrail(data.tree, previous));
      setSelection(null);
      if (last) setPlaying(false);
    }
    function load() {
      cache.load(commitIndex)
        .then((data) => {
          if (active) display(data);
        })
        .catch((error) => {
          if (!active || (error instanceof DOMException && error.name === "AbortError")) return;
          setPlaying(false);
          setStateError(errorText(error));
        });
    }
    const cached = cache.get(commitIndex);
    let timer: number | undefined;
    if (cached) display(cached);
    else if (cache.hasPending(commitIndex)) load();
    else timer = window.setTimeout(load, 80);
    return () => { active = false; window.clearTimeout(timer); };
  }, [repo, commitIndex, stateCache]);

  const chooseCommit = useCallback((index: number) => {
    if (index === commitIndex) return;
    if (Math.floor(index / pageSize) * pageSize !== offset) {
      setCommits([]);
      setPageError("");
    }
    setStateError("");
    setCommitIndex(index);
  }, [commitIndex, offset]);

  useEffect(() => {
    if (!playing || !repo || !stateCache || state?.index !== commitIndex || stateError || commitIndex >= repo.commitCount - 1) return;
    const next = commitIndex + 1;
    void stateCache.load(next).catch(() => {});
    const timer = window.setTimeout(() => chooseCommit(next), 1000 / speed);
    return () => window.clearTimeout(timer);
  }, [repo, state, playing, stateError, commitIndex, speed, chooseCommit, stateCache]);

  function seek(index: number) {
    setPlaying(false);
    stateCache?.cancelExcept(index);
    chooseCommit(index);
  }

  function togglePlayback() {
    if (!repo) return;
    if (playing) {
      setPlaying(false);
      stateCache?.cancelExcept(commitIndex);
      return;
    }
    if (commitIndex === repo.commitCount - 1) chooseCommit(0);
    setPlaying(true);
  }

  function navigate(index: number) {
    setSelection({ directory: trail[index] });
    setTrail(trail.slice(0, index + 1));
  }

  function openDirectory(directory: Directory) {
    const viewed = trail.at(-1);
    if (!viewed) return;
    function find(parent: Directory, ancestors: Directory[]): Directory[] | undefined {
      if (parent === directory) return ancestors;
      for (const child of parent.directories ?? []) {
        if (directory === child || directory.path.startsWith(child.path + "/")) {
          const match = find(child, [...ancestors, child]);
          if (match) return match;
        }
      }
    }
    const path = find(viewed, []);
    if (path) {
      setTrail([...trail, ...path]);
      setSelection({ directory });
    }
  }

  function openTreeBranch(directory: Directory) {
    if (!state) return;
    setPlaying(false);
    stateCache?.cancelExcept(commitIndex);
    setTrail(directory === state.tree ? [state.tree] : [state.tree, directory]);
    setSelection({ directory });
    setView("treemap");
    requestAnimationFrame(() => mapHeading.current?.focus({ preventScroll: true }));
  }

  const activeState = state?.index === commitIndex ? state : null;
  const commit = activeState?.commit ?? commits.find((commit) => commit.index === commitIndex);
  const directory = state ? trail.at(-1) : undefined;
  const selected = selection ?? (directory ? { directory } : null);
  const mapTotals = useMemo(() => {
    if (!directory || !state) return { count: 0, size: 0 };
    if (!showImages) return nonImageTotals(directory);
    return {
      count: directory === state.tree ? state.fileCount : countFiles(directory),
      size: directory.size,
    };
  }, [directory, state, showImages]);

  return (
    <main className="page">
      <header className="masthead">
        <span className="brand-mark" aria-hidden="true"><i/><i/><i/></span>
        <span>GitHub Time-Lapse</span>
      </header>

      <section className="intro" aria-labelledby="title">
        <h1 id="title">Explore a repo’s history.</h1>
        <p>See how a GitHub repository’s file tree changes from commit to commit.</p>
        <form onSubmit={submit}>
          <label htmlFor="repository">Public GitHub repository</label>
          <div className="search">
            <input id="repository" value={input} onChange={(event) => setInput(event.target.value)}
              placeholder="https://github.com/owner/repository" required autoComplete="off"
              autoCapitalize="none" spellCheck={false} maxLength={300} />
            <Button type="submit" disabled={Boolean(stage)}>Analyze repository</Button>
          </div>
        </form>
        {!repo && <div className="examples">
          <span>Try</span>
          {examples.map((example) => <Button variant="outline" key={example} disabled={Boolean(stage)}
            onClick={() => { setInput(example); void analyze(example); }}>{example}</Button>)}
        </div>}
        {error && !repo && <p className="error" role="alert">{error}</p>}
        {!repo && <RecentRepositories items={recent} disabled={Boolean(stage)} unavailable={recentError}
          open={(repository) => { setInput(repository); void analyze(repository, "saved"); }}/>}
      </section>

      {stage && !repo && <section className="loading panel" role="status"><span aria-hidden="true" />{stage}</section>}
      {repo && <section className="workspace" aria-label="Repository analysis">
        <div className="commit-bar panel">
          <div className="repo-identity">
            <h2>{repo.repository}</h2>
            <p>{repo.branch} <span>·</span> {repo.commitCount.toLocaleString()} commits</p>
            {repo.tip && repo.checkedAt && <p>
              Analyzed tip <code title={repo.tip}>{repo.tip.slice(0, 7)}</code>
              <span>·</span> Checked <time dateTime={repo.checkedAt}>{new Date(repo.checkedAt).toLocaleString()}</time>
            </p>}
            <button className="refresh-analysis" type="button" disabled={Boolean(stage)}
              onClick={() => void analyze(repo.repository, "refresh")}>Refresh analysis</button>
          </div>
          <div className="commit-select">
            <label htmlFor="commit">Commit {commitIndex + 1} of {repo.commitCount}</label>
            <div className="commit-fields">
              <button type="button" disabled={commitIndex === 0}
                onClick={() => seek(commitIndex - 1)}>Previous</button>
              <select id="commit" value={commits.some((item) => item.index === commitIndex) ? commitIndex : ""}
                onChange={(event) => { if (event.target.value !== "") seek(Number(event.target.value)); }}>
                {!commits.some((item) => item.index === commitIndex) &&
                  <option value="">{pageError ? "Unavailable" : "Loading commits"}</option>}
                {commits.map((item) => <option key={item.hash} value={item.index}>
                  {item.index + 1}. {item.hash.slice(0, 7)} · {item.message.trim().split("\n")[0] || "(no message)"}
                </option>)}
              </select>
              <button type="button" disabled={commitIndex >= repo.commitCount - 1}
                onClick={() => seek(commitIndex + 1)}>Next</button>
            </div>
          </div>
        </div>
        {stage && <p className="loading panel" role="status"><span aria-hidden="true"/>{stage}</p>}
        {error && <p className="error" role="alert">{error}</p>}
        {pageError && <p className="error" role="alert">{pageError}</p>}
        <Timeline index={commitIndex} total={repo.commitCount} playing={playing} speed={speed}
          busy={!activeState && !stateError} series={historyStats?.series} seek={seek} setSpeed={setSpeed}
          restart={() => seek(0)} toggle={togglePlayback} />
        {commit && <div className="commit-meta">
          <code>{commit.hash.slice(0, 7)}</code>
          <span>{commit.author} · <time dateTime={commit.authoredAt}>{commit.authoredAt.slice(0, 10)}</time></span>
          {commit.message.trim().includes("\n") ? <details className="commit-message">
            <summary>{commit.message.trim().split("\n")[0]}</summary>
            <p>{commit.message.trim().split("\n").slice(1).join("\n").trim()}</p>
          </details> : <strong>{commit.message.trim() || "(no message)"}</strong>}
        </div>}
        {stateError && <p className="error" role="alert">{stateError}</p>}
        {state && <div className="view-controls" role="group" aria-label="Visualization">
          <button type="button" aria-pressed={view === "treemap"} onClick={() => setView("treemap")}>Treemap</button>
          <button type="button" aria-pressed={view === "tree"} onClick={() => setView("tree")}>Tree</button>
        </div>}
        {state && view === "tree" && <div aria-busy={!activeState && !stateError}>
          {historyStats?.treeBranches ? <RepositoryTree state={state} history={historyStats} openDirectory={openTreeBranch}/>
            : <p className="loading panel" role="status">
              {statsError ? "Tree view could not load the branch history."
                : historyStats ? "Restart the Go API and analyze the repository again to load branch history."
                : "Loading branch history…"}
            </p>}
        </div>}
        {state && directory && view === "treemap" && <div className="visualization" aria-busy={!activeState && !stateError}>
          <section className="map-panel panel" aria-labelledby="map-heading">
            <div className="panel-head">
              <div>
                <h3 id="map-heading" ref={mapHeading} tabIndex={-1}>File treemap</h3>
                <nav className="breadcrumbs" aria-label="Repository path">
                  {trail.map((part, index) => <button type="button" key={index}
                    aria-label={index === 0 ? "root" : part.name}
                    aria-current={index === trail.length - 1 ? "location" : undefined}
                    onClick={() => navigate(index)}>{index === 0 ? "root" : part.name}</button>)}
                </nav>
              </div>
              <div className="map-options">
                <label><input type="checkbox" checked={showImages}
                  onChange={(event) => setShowImages(event.target.checked)} /> Show images</label>
                <span className="total">{mapTotals.count.toLocaleString()} {mapTotals.count === 1 ? "file" : "files"}
                  {showImages ? "" : " shown"} · {bytes(mapTotals.size)}</span>
              </div>
            </div>
            <ChangeLegend counts={state.statistics.changes}/>
            <Treemap directory={directory}
              commitHash={state.commit.hash}
              showImages={showImages}
              selectedFile={selected && "file" in selected ? selected.file : undefined}
              inspectFile={(file) => setSelection({ file })}
              inspectDirectory={(directory) => setSelection({ directory })} />
          </section>
          <aside className="inspector panel" aria-labelledby="inspector-title">
            <h3 id="inspector-title">Inspector</h3>
            {selected && ("file" in selected ? <>
              <p className="node-path">{selected.file.path}</p>
              <dl>
                <div><dt>Size</dt><dd>{bytes(selected.file.size)}</dd></div>
                <div><dt>Type</dt><dd>{selected.file.mode === "160000" ? "Submodule"
                  : selected.file.mode === "120000" ? "Symbolic link"
                  : selected.file.binary ? "Binary" : (selected.file.language ?? "File")}</dd></div>
                <div><dt>Object</dt><dd title={selected.file.objectId}><code>{selected.file.objectId.slice(0, 12)}</code></dd></div>
                <div><dt>Last changed</dt><dd><a href={`https://github.com/${repo.repository}/commit/${selected.file.updatedIn}`}
                  target="_blank" rel="noreferrer"><code>{selected.file.updatedIn.slice(0, 7)}</code></a></dd></div>
              </dl>
            </> : <>
              <p className="node-path">{selected.directory.path || "/"}</p>
              <dl>
                <div><dt>Size</dt><dd>{bytes(selected.directory.size)}</dd></div>
                <div><dt>Files</dt><dd>{countFiles(selected.directory).toLocaleString()}</dd></div>
              </dl>
              {selected.directory !== directory && <button type="button" className="open-directory"
                onClick={() => openDirectory(selected.directory)}>Open directory</button>}
              <h4>Languages by byte size</h4>
              <LanguageBreakdown distribution={selected.directory === state.tree
                ? state.statistics.languageBytes : directoryLanguages(selected.directory)}/>
            </>)}
            <h4>{directory.name === "." ? "Root entries" : "Entries in " + directory.name}</h4>
            <ul>
              {(directory.directories ?? []).map((dir, index) => <li key={"d" + index}>
                <button type="button" onClick={() => openDirectory(dir)} title={dir.path}>
                  <span>{dir.name}/</span><span>{bytes(dir.size)}</span>
                </button>
              </li>)}
              {(directory.files ?? []).map((file, index) => <li key={"f" + index}>
                <button type="button" onClick={() => setSelection({ file })} title={file.path}>
                  <span>{file.name}</span><span>{bytes(file.size)}</span>
                </button>
              </li>)}
            </ul>
            {!directory.files?.length && !directory.directories?.length && <p className="muted">Empty directory</p>}
          </aside>
        </div>}
        {activeState && <Statistics state={activeState} history={historyStats}/>}
        {statsError && <p className="error" role="alert">{statsError}</p>}
      </section>}
    </main>
  );
}
