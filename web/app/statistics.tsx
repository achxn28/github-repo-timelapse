import { bytes } from "./api";
import type { ChangeCounts, Directory, HistoryStatistics, TreeState } from "./api";
import { languageColor } from "./treemap";

export function directoryLanguages(directory: Directory): Record<string, number> {
  const languages: Record<string, number> = Object.create(null);
  function visit(dir: Directory) {
    for (const file of dir.files ?? []) {
      const language = file.language ?? "Unclassified";
      languages[language] = (languages[language] ?? 0) + file.size;
    }
    for (const child of dir.directories ?? []) visit(child);
  }
  visit(directory);
  return languages;
}

export function LanguageBreakdown({ distribution }: { distribution: Record<string, number> }) {
  const values = Object.entries(distribution)
    .filter(([, size]) => size > 0)
    .sort(([a, aSize], [b, bSize]) => bSize - aSize || a.localeCompare(b));
  const total = values.reduce((sum, [, size]) => sum + size, 0);
  if (!total) return <p className="muted">No bytes to classify.</p>;
  return <>
    <div className="language-bar" aria-hidden="true">
      {values.map(([language, size]) => <span key={language}
        style={{ width: (size / total * 100) + "%", background: languageColor(language) }}/>)}
    </div>
    <ul className="language-list" aria-label="Bytes by language">
      {values.map(([language, size]) => <li key={language}>
        <i style={{ background: languageColor(language) }}/><span>{language}</span><strong>{bytes(size)}</strong>
      </li>)}
    </ul>
  </>;
}

function historySpan(seconds: number) {
  if (seconds === 0) return "0 days";
  if (seconds < 86400) return "Less than a day";
  const days = Math.floor(seconds / 86400);
  return days.toLocaleString() + (days === 1 ? " day" : " days");
}

export function ChangeLegend({ counts }: { counts: ChangeCounts }) {
  return <ul className="change-legend" aria-label="Changes at this commit">
    <li data-kind="added"><i/> Added <strong>{counts.added}</strong></li>
    <li data-kind="modified"><i/> Modified <strong>{counts.modified}</strong></li>
    <li data-kind="deleted"><i/> Deleted <strong>{counts.deleted}</strong></li>
    <li data-kind="renamed"><i/> Renamed <strong>{counts.renamed}</strong></li>
  </ul>;
}

export default function Statistics({ state, history }: { state: TreeState; history?: HistoryStatistics }) {
  return <section className="statistics panel" aria-labelledby="stats-title">
    <div>
      <h3 id="stats-title">Repository statistics</h3>
      <dl className="stat-grid">
        <div><dt>Files</dt><dd>{state.fileCount.toLocaleString()}</dd></div>
        <div><dt>Directories</dt><dd>{state.statistics.directoryCount.toLocaleString()}</dd></div>
        <div><dt>Total size</dt><dd>{bytes(state.tree.size)}</dd></div>
        {history && <>
          <div><dt>Analyzed commits</dt><dd>{history.commitCount.toLocaleString()}</dd></div>
          <div><dt>Recorded authors</dt><dd>{history.recordedAuthors.toLocaleString()}</dd></div>
          <div><dt>History span</dt><dd>{historySpan(history.historySpanSeconds)}</dd></div>
        </>}
      </dl>
    </div>
    <div>
      <h4>Languages by byte size</h4>
      <LanguageBreakdown distribution={state.statistics.languageBytes}/>
    </div>
  </section>;
}
