import type { SavedRepository } from "./api";

export default function RecentRepositories({ items, disabled, unavailable, open }: {
  items: SavedRepository[];
  disabled: boolean;
  unavailable: boolean;
  open: (repository: string) => void;
}) {
  if (!items.length) {
    return unavailable ? <p className="recent-unavailable">Recent analyses are unavailable.</p> : null;
  }
  return <section className="recent-repositories" aria-labelledby="recent-heading">
    <h2 id="recent-heading">Recently analyzed</h2>
    <ul>
      {items.map((item) => <li key={item.repository}>
        <button type="button" disabled={disabled} onClick={() => open(item.repository)}>
          <strong>{item.repository}</strong>
          <span><code>{item.branch}</code> <span aria-hidden="true">·</span> Checked{" "}
            <time dateTime={item.checkedAt}>{new Date(item.checkedAt).toLocaleString()}</time></span>
        </button>
      </li>)}
    </ul>
  </section>;
}
