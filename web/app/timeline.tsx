"use client";

import { useEffect, useRef } from "react";
import { bytes } from "./api";
import type { HistoryPoint } from "./api";

export const speeds = [0.5, 1, 2, 4];

function Trend({
  label, series, field, index,
}: {
  label: string; series: HistoryPoint[]; field: keyof HistoryPoint; index: number;
}) {
  const canvas = useRef<HTMLCanvasElement>(null);
  useEffect(() => {
    const element = canvas.current;
    if (!element || !series.length) return;
    const render = () => {
      const { width, height } = element.getBoundingClientRect();
      const ratio = window.devicePixelRatio || 1;
      element.width = Math.max(1, Math.round(width * ratio));
      element.height = Math.max(1, Math.round(height * ratio));
      const context = element.getContext("2d");
      if (!context) return;
      const maximum = series.reduce((max, point) => Math.max(max, point[field]), 1);
      const inset = 3 * ratio;
      const span = element.height - inset * 2;
      context.beginPath();
      for (let i = 0; i < series.length; i++) {
        const x = i * (element.width - 1) / Math.max(1, series.length - 1);
        const y = element.height - inset - series[i][field] / maximum * span;
        if (i === 0) context.moveTo(x, y);
        else context.lineTo(x, y);
        if (series.length === 1) context.lineTo(element.width, y);
      }
      context.strokeStyle = field === "size" ? "#a9bbe0" : "#86dce8";
      context.lineWidth = 1.5 * ratio;
      context.stroke();
    };
    render();
    const observer = new ResizeObserver(render);
    observer.observe(element);
    return () => observer.disconnect();
  }, [series, field]);

  const value = series[index]?.[field] ?? 0;
  const progress = index / Math.max(1, series.length - 1) * 100;
  return <div className="trend">
    <div><span>{label}</span><strong>{field === "size" ? bytes(value) : value.toLocaleString()}</strong></div>
    <div className="trend-plot">
      <canvas ref={canvas} aria-hidden="true"/>
      <i aria-hidden="true" style={{ left: progress + "%" }}/>
    </div>
  </div>;
}

export default function Timeline({
  index, total, playing, speed, busy, series, toggle, restart, seek, setSpeed,
}: {
  index: number; total: number; playing: boolean; speed: number; busy: boolean;
  series?: HistoryPoint[]; toggle: () => void; restart: () => void;
  seek: (index: number) => void; setSpeed: (speed: number) => void;
}) {
  return <section className="timeline panel" aria-labelledby="timeline-title">
    <div className="timeline-controls">
      <h3 id="timeline-title">Timeline</h3>
      <button className="primary" type="button" onClick={toggle} disabled={total < 2 && !playing}>
        {playing ? "Pause" : "Play"}
      </button>
      <button type="button" onClick={restart} disabled={index === 0 && !playing}>Restart</button>
      <label className="speed">Speed
        <select value={speed} onChange={(event) => setSpeed(Number(event.target.value))}>
          {speeds.map((speed) => <option key={speed} value={speed}>{speed}×</option>)}
        </select>
      </label>
      <span className="timeline-position">{(index + 1).toLocaleString()} / {total.toLocaleString()}</span>
    </div>
    <input type="range" className="scrubber" min={1} max={total} value={index + 1}
      disabled={total < 2} aria-label="Commit timeline" aria-valuetext={`Commit ${index + 1} of ${total}`}
      onChange={(event) => seek(Number(event.target.value) - 1)} />
    <div className="timeline-labels"><span>First commit</span>
      {busy && <span role="status">Loading selected commit…</span>}<span>Latest</span></div>
    {series?.length ? <div className="trends" aria-label="Repository history trends">
      <Trend label="Files over time" series={series} field="fileCount" index={index}/>
      <Trend label="Size over time" series={series} field="size" index={index}/>
    </div> : null}
  </section>;
}
