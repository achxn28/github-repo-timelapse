"use client";

import { useEffect, useRef, useState } from "react";
import type { FormEvent } from "react";
import { api, bytes, errorText } from "./api";
import type { Commit, Directory, FileNode, Job, Repository, TreeState } from "./api";
import { Button } from "../components/ui/button";
import Treemap from "./treemap";

const pageSize = 25;
const examples = ["octocat/Hello-World", "golang/example", "sindresorhus/slugify"];

type Selection = { directory: Directory } | { file: FileNode };

function countFiles(dir: Directory): number {
  return (dir.files?.length ?? 0) + (dir.directories ?? [])
    .reduce((total, child) => total + countFiles(child), 0);
}

export default function Home() {
  const [input, setInput] = useState("");
  const [stage, setStage] = useState("");
  const [error, setError] = useState("");
  const [repo, setRepo] = useState<Repository | null>(null);
  const [commits, setCommits] = useState<Commit[]>([]);
  const [commitIndex, setCommitIndex] = useState(0);
  const [state, setState] = useState<TreeState | null>(null);
  const [stateError, setStateError] = useState("");
  const [pageError, setPageError] = useState("");
  const [trail, setTrail] = useState<Directory[]>([]);
  const [selection, setSelection] = useState<Selection | null>(null);
  const currentRequest = useRef<AbortController | null>(null);
  const offset = Math.floor(commitIndex / pageSize) * pageSize;

  useEffect(() => () => currentRequest.current?.abort(), []);

  async function analyze(repository: string) {
    if (currentRequest.current) return;
    const request = new AbortController();
    currentRequest.current = request;
    setError("");
    setRepo(null);
    setState(null);
    setCommits([]);
    setPageError("");
    setStateError("");
    setStage("Validating repository");
    const signal = request.signal;
    try {
      let job = await api<Job>("/repositories/analyze", {
        method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ repository }), signal,
      });
      while (job.status === "running") {
        setStage(job.stage);
        await new Promise((resolve) => setTimeout(resolve, 650));
        job = await api<Job>("/jobs/" + job.jobId, { signal });
      }
      if (!job.analysisId) throw new Error(job.error ?? "Analysis failed.");
      const result = await api<Repository>("/repositories/" + job.analysisId, { signal });
      setCommitIndex(result.commitCount - 1);
      setRepo(result);
    } catch (error) {
      if (!signal.aborted) setError(errorText(error));
    } finally {
      if (!signal.aborted) setStage("");
      if (currentRequest.current === request) currentRequest.current = null;
    }
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    void analyze(input);
  }

  useEffect(() => {
    if (!repo) return;
    const request = new AbortController();
    api<{ commits: Commit[] }>("/repositories/" + repo.analysisId +
      "/commits?offset=" + offset + "&limit=" + pageSize, { signal: request.signal })
      .then((data) => setCommits(data.commits))
      .catch((error) => { if (!request.signal.aborted) setPageError(errorText(error)); });
    return () => request.abort();
  }, [repo, offset]);

  useEffect(() => {
    if (!repo) return;
    const request = new AbortController();
    api<TreeState>("/repositories/" + repo.analysisId + "/state/" + commitIndex, { signal: request.signal })
      .then((data) => {
        setState(data);
        setTrail([data.tree]);
        setSelection({ directory: data.tree });
      })
      .catch((error) => { if (!request.signal.aborted) setStateError(errorText(error)); });
    return () => request.abort();
  }, [repo, commitIndex]);

  function chooseCommit(index: number) {
    if (index === commitIndex) return;
    if (Math.floor(index / pageSize) * pageSize !== offset) {
      setCommits([]);
      setPageError("");
    }
    setStateError("");
    setCommitIndex(index);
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

  const commit = commits.find((commit) => commit.index === commitIndex);
  const activeState = state?.index === commitIndex ? state : null;
  const directory = activeState ? trail.at(-1) : undefined;
  const visibleFileCount = directory && activeState
    ? (directory === activeState.tree ? activeState.fileCount : countFiles(directory))
    : 0;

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
        {error && <p className="error" role="alert">{error}</p>}
      </section>

      {stage && <section className="loading panel" role="status"><span aria-hidden="true" />{stage}</section>}
      {repo && <section className="workspace" aria-label="Repository analysis">
        <div className="commit-bar panel">
          <div className="repo-identity">
            <h2>{repo.repository}</h2>
            <p>{repo.branch} <span>·</span> {repo.commitCount.toLocaleString()} commits</p>
          </div>
          <div className="commit-select">
            <label htmlFor="commit">Commit {commitIndex + 1} of {repo.commitCount}</label>
            <div className="commit-fields">
              <button type="button" disabled={commitIndex === 0}
                onClick={() => chooseCommit(commitIndex - 1)}>Previous</button>
              <select id="commit" value={commit?.index ?? ""} onChange={(event) => chooseCommit(Number(event.target.value))}>
                {!commit && <option value="">{pageError ? "Unavailable" : "Loading commits"}</option>}
                {commits.map((item) => <option key={item.hash} value={item.index}>
                  {item.index + 1}. {item.hash.slice(0, 7)} · {item.message.trim().split("\n")[0] || "(no message)"}
                </option>)}
              </select>
              <button type="button" disabled={commitIndex >= repo.commitCount - 1}
                onClick={() => chooseCommit(commitIndex + 1)}>Next</button>
            </div>
          </div>
        </div>
        {pageError && <p className="error" role="alert">{pageError}</p>}
        {commit && <div className="commit-meta">
          <code>{commit.hash.slice(0, 7)}</code>
          <span>{commit.author} · <time dateTime={commit.authoredAt}>{commit.authoredAt.slice(0, 10)}</time></span>
          <strong>{commit.message.trim().split("\n")[0] || "(no message)"}</strong>
        </div>}
        {stateError && <p className="error" role="alert">{stateError}</p>}
        {!activeState && !stateError && <p className="loading panel" role="status">Reconstructing the commit tree…</p>}
        {activeState && directory && <div className="visualization">
          <section className="map-panel panel" aria-labelledby="map-heading">
            <div className="panel-head">
              <div>
                <h3 id="map-heading">File treemap</h3>
                <nav className="breadcrumbs" aria-label="Repository path">
                  {trail.map((part, index) => <button type="button" key={index}
                    aria-label={index === 0 ? "root" : part.name}
                    aria-current={index === trail.length - 1 ? "location" : undefined}
                    onClick={() => navigate(index)}>{index === 0 ? "root" : part.name}</button>)}
                </nav>
              </div>
              <span className="total">{visibleFileCount.toLocaleString()} {visibleFileCount === 1 ? "file" : "files"} · {bytes(directory.size)}</span>
            </div>
            <Treemap directory={directory}
              selectedFile={selection && "file" in selection ? selection.file : undefined}
              inspectFile={(file) => setSelection({ file })}
              inspectDirectory={(directory) => setSelection({ directory })} />
          </section>
          <aside className="inspector panel" aria-labelledby="inspector-title">
            <h3 id="inspector-title">Inspector</h3>
            {selection && ("file" in selection ? <>
              <p className="node-path">{selection.file.path}</p>
              <dl>
                <div><dt>Size</dt><dd>{bytes(selection.file.size)}</dd></div>
                <div><dt>Type</dt><dd>{selection.file.mode === "160000" ? "Submodule"
                  : selection.file.mode === "120000" ? "Symbolic link"
                  : selection.file.binary ? "Binary" : (selection.file.language ?? "File")}</dd></div>
                <div><dt>Object</dt><dd title={selection.file.objectId}><code>{selection.file.objectId.slice(0, 12)}</code></dd></div>
              </dl>
            </> : <>
              <p className="node-path">{selection.directory.path || "/"}</p>
              <dl>
                <div><dt>Size</dt><dd>{bytes(selection.directory.size)}</dd></div>
                <div><dt>Files</dt><dd>{countFiles(selection.directory).toLocaleString()}</dd></div>
              </dl>
              {selection.directory !== directory && <button type="button" className="open-directory"
                onClick={() => openDirectory(selection.directory)}>Open directory</button>}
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
      </section>}
    </main>
  );
}
