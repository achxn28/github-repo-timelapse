"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { MouseEvent } from "react";
import { bytes, countFiles } from "./api";
import type { Directory, HistoryStatistics, TreeState } from "./api";

const width = 720;
const height = 390;
const origin = { x: 360, y: 353 };
const slots = [
  { x: -152, height: 0.86, color: "#8ed4aa" },
  { x: 155, height: 0.84, color: "#8dcfc7" },
  { x: -216, height: 0.64, color: "#b9d69c" },
  { x: 227, height: 0.62, color: "#91c5db" },
  { x: -197, height: 0.43, color: "#b6afdf" },
  { x: 204, height: 0.40, color: "#c9ca88" },
  { x: -135, height: 0.27, color: "#d7b58c" },
  { x: 143, height: 0.24, color: "#a3c6a3" },
];
const rootColor = "#a5d99e";

type Point = { x: number; y: number };
type Metric = { size: number; files: number };
type Limb = Metric & { path: string; peak: number; slot: number };
type Frame = Metric & { limbs: Limb[] };
type Hotspot = { path: string; start: Point; joint: Point; tip: Point; radius: number };

function curve(ctx: CanvasRenderingContext2D, start: Point, joint: Point, tip: Point,
  stroke: string, thickness: number) {
  ctx.strokeStyle = stroke;
  ctx.lineWidth = thickness;
  ctx.lineCap = "round";
  ctx.beginPath();
  ctx.moveTo(start.x, start.y);
  ctx.quadraticCurveTo(joint.x, joint.y, tip.x, tip.y);
  ctx.stroke();
}

function leaves(ctx: CanvasRenderingContext2D, tip: Point, scale: number, color: string, count: number, seed: number) {
  for (let i = 0; i < Math.min(count, 28); i++) {
    const angle = i * 2.399963 + seed;
    const distance = Math.sqrt(i) * scale * 0.7;
    ctx.save();
    ctx.globalAlpha *= 0.5 + (i % 4) * 0.13;
    ctx.fillStyle = color;
    ctx.beginPath();
    ctx.ellipse(tip.x + Math.cos(angle) * distance, tip.y + Math.sin(angle) * distance * 0.66,
      scale * (0.78 + (i % 3) * 0.16), scale * 0.34, angle * 0.75, 0, 2 * Math.PI);
    ctx.fill();
    ctx.restore();
  }
}

function draw(canvas: HTMLCanvasElement, frame: Frame, peak: Metric): Hotspot[] {
  const bounds = canvas.getBoundingClientRect();
  if (!bounds.width || !bounds.height) return [];
  const ratio = window.devicePixelRatio || 1;
  const renderWidth = Math.round(bounds.width * ratio);
  const renderHeight = Math.round(bounds.height * ratio);
  if (canvas.width !== renderWidth || canvas.height !== renderHeight) {
    canvas.width = renderWidth;
    canvas.height = renderHeight;
  }
  const ctx = canvas.getContext("2d");
  if (!ctx) return [];
  ctx.setTransform(renderWidth / width, 0, 0, renderHeight / height, 0, 0);
  ctx.clearRect(0, 0, width, height);
  curve(ctx, {x: 55, y: origin.y}, {x: 360, y: origin.y + 12}, {x: 665, y: origin.y},
    "#304f43", 1.4);
  if (frame.files < 0.05) return [];

  const trunkHeight = 69 + Math.sqrt(frame.files / Math.max(1, peak.files)) * 171;
  const thickness = 4 + Math.sqrt(frame.size / Math.max(1, peak.size)) * 40;
  const base = origin.y + 1;
  // Tapered, slightly curved trunk. Width is measured at the base.
  const bark = ctx.createLinearGradient(origin.x - thickness / 2, 0, origin.x + thickness / 2, 0);
  bark.addColorStop(0, "#725844");
  bark.addColorStop(0.62, "#b49773");
  bark.addColorStop(1, "#83674f");
  ctx.fillStyle = bark;
  ctx.beginPath();
  ctx.moveTo(origin.x - thickness / 2, base);
  ctx.bezierCurveTo(origin.x - thickness * 0.28, base - trunkHeight * 0.32,
    origin.x - 9, base - trunkHeight * 0.72, origin.x + 7, base - trunkHeight);
  ctx.bezierCurveTo(origin.x + 1, base - trunkHeight * 0.71,
    origin.x + thickness * 0.21, base - trunkHeight * 0.28, origin.x + thickness / 2, base);
  ctx.closePath();
  ctx.fill();
  for (const side of [-1, 1]) {
    curve(ctx, {x: origin.x + side * thickness * 0.25, y: base - 4},
      {x: origin.x + side * thickness * 0.72, y: base},
      {x: origin.x + side * thickness, y: base + 2}, "#876c56", Math.max(1.5, thickness * 0.14));
  }

  const hotspots: Hotspot[] = [];
  for (const limb of frame.limbs) {
    if (limb.files < 0.05) continue;
    const growth = Math.sqrt(Math.min(1, limb.files / Math.max(1, limb.peak)));
    ctx.save();
    ctx.globalAlpha = Math.min(1, growth * 4);
    if (limb.slot < 0) {
      const tip = {x: origin.x + 7, y: base - trunkHeight};
      leaves(ctx, tip, 5 + growth * 6, rootColor, 3 + Math.ceil(growth * 21), 0);
      hotspots.push({path: "", start: tip, joint: tip, tip, radius: 27 * growth + 8});
      ctx.restore();
      continue;
    }

    const slot = slots[limb.slot];
    const start = {x: origin.x, y: base - trunkHeight * slot.height * 0.8};
    const tip = {
      x: origin.x + slot.x * (0.16 + growth * 0.84),
      y: base - trunkHeight * slot.height - 8 - growth * 25,
    };
    const joint = {x: start.x + (tip.x - start.x) * 0.58, y: start.y - 4};
    const branchWidth = 1.8 + Math.sqrt(limb.size / Math.max(1, peak.size)) * 12;
    curve(ctx, start, joint, tip, "#a78866", branchWidth);
    const fork = {x: start.x + (tip.x - start.x) * 0.63, y: start.y + (tip.y - start.y) * 0.48};
    const twig = {x: tip.x - Math.sign(slot.x) * (12 + 20 * growth), y: tip.y - (10 + 14 * growth)};
    curve(ctx, fork, {x: (fork.x + twig.x) / 2, y: fork.y - 7}, twig, "#a78866", branchWidth * 0.46);
    leaves(ctx, tip, 5 + growth * 7, slot.color, 2 + Math.ceil(growth * 25), limb.slot);
    leaves(ctx, twig, 3.7 + growth * 4, slot.color, 2 + Math.ceil(growth * 10), limb.slot + 1);
    hotspots.push({path: limb.path, start, joint, tip, radius: 11 + growth * 25});
    ctx.restore();
  }
  return hotspots;
}

function hitBranch(point: Point, hotspots: Hotspot[]) {
  let nearest: Hotspot | undefined;
  let distance = Infinity;
  for (const spot of hotspots) {
    for (let step = 2; step <= 10; step++) {
      const t = step / 10;
      const u = 1 - t;
      const x = u * u * spot.start.x + 2 * u * t * spot.joint.x + t * t * spot.tip.x;
      const y = u * u * spot.start.y + 2 * u * t * spot.joint.y + t * t * spot.tip.y;
      const gap = Math.hypot(point.x - x, point.y - y);
      if (gap < Math.min(distance, step > 7 ? spot.radius : 11)) {
        nearest = spot;
        distance = gap;
      }
    }
  }
  return nearest?.path;
}

export default function RepositoryTree({ state, history, openDirectory }: {
  state: TreeState; history: HistoryStatistics; openDirectory: (directory: Directory) => void;
}) {
  const canvas = useRef<HTMLCanvasElement>(null);
  const current = useRef<Frame | null>(null);
  const hotspots = useRef<Hotspot[]>([]);
  const [hovered, setHovered] = useState<string>();
  const branches = history.treeBranches;
  const peak = useMemo(() => history.series.reduce(
    (value, point) => ({size: Math.max(value.size, point.size), files: Math.max(value.files, point.fileCount)}),
    {size: 0, files: 0}), [history.series]);

  const folders = useMemo(() => new Map((state.tree.directories ?? []).map(
    (directory) => [directory.path, {directory, size: directory.size, files: countFiles(directory)}])),
  [state.tree]);
  const target = useMemo<Frame>(() => ({
    size: state.tree.size,
    files: state.fileCount,
    limbs: [
      {path: "", slot: -1, peak: history.peakRootFiles, files: state.tree.files?.length ?? 0,
        size: (state.tree.files ?? []).reduce((sum, file) => sum + file.size, 0)},
      ...branches.map(({path, peakFiles}, slot) => ({
        path, slot, peak: peakFiles, files: folders.get(path)?.files ?? 0, size: folders.get(path)?.size ?? 0,
      })),
    ],
  }), [branches, folders, history.peakRootFiles, state]);

  const paint = useCallback((frame: Frame) => {
    if (canvas.current) hotspots.current = draw(canvas.current, frame, peak);
  }, [peak]);

  useEffect(() => {
    const element = canvas.current;
    if (!element) return;
    const observer = new ResizeObserver(() => { if (current.current) paint(current.current); });
    observer.observe(element);
    return () => observer.disconnect();
  }, [paint]);

  useEffect(() => {
    const before = current.current;
    if (!before || window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
      current.current = target;
      paint(target);
      return;
    }
    let frame = 0;
    const start = performance.now();
    const prior = new Map(before.limbs.map((limb) => [limb.path, limb]));
    function step(now: number) {
      if (!before) return;
      const progress = Math.max(0, Math.min(1, (now - start) / 230));
      const eased = 1 - (1 - progress) ** 3;
      const mix = (from: number, to: number) => from + (to - from) * eased;
      current.current = {
        size: mix(before.size, target.size),
        files: mix(before.files, target.files),
        limbs: target.limbs.map((limb) => ({
          ...limb,
          size: mix(prior.get(limb.path)?.size ?? 0, limb.size),
          files: mix(prior.get(limb.path)?.files ?? 0, limb.files),
        })),
      };
      paint(current.current);
      if (progress < 1) frame = requestAnimationFrame(step);
    }
    frame = requestAnimationFrame(step);
    return () => cancelAnimationFrame(frame);
  }, [target, paint]);

  function branchAt(event: MouseEvent<HTMLCanvasElement>) {
    const rect = event.currentTarget.getBoundingClientRect();
    return hitBranch({
      x: (event.clientX - rect.left) * width / rect.width,
      y: (event.clientY - rect.top) * height / rect.height,
    }, hotspots.current);
  }

  const root = target.limbs[0];
  const branchSlots = new Map(branches.map(({path}, index) => [path, index]));
  const orderedFolders = [...folders.values()].sort((a, b) =>
    (branchSlots.get(a.directory.path) ?? slots.length) - (branchSlots.get(b.directory.path) ?? slots.length));
  const activePath = hovered === "" && root.files ? "Root files"
    : hovered === undefined ? undefined : folders.get(hovered)?.directory.name;
  const shownFolders = orderedFolders.filter(({directory}) => branchSlots.has(directory.path));
  const otherFolders = orderedFolders.filter(({directory}) => !branchSlots.has(directory.path));

  function folderButton({directory, size, files}: (typeof orderedFolders)[number]) {
    const slot = branchSlots.get(directory.path);
    return <li key={directory.path}>
      <button type="button" aria-label={`Open ${directory.name} in treemap`}
        onClick={() => openDirectory(directory)} data-hovered={hovered === directory.path}>
        <i aria-hidden="true" style={{ background: slot === undefined ? undefined : slots[slot].color }}/>
        <span>{directory.name}/<small>{files.toLocaleString()} {files === 1 ? "file" : "files"}</small></span>
        <span>{bytes(size)}</span>
      </button>
    </li>;
  }

  return <section className="growth-layout" aria-label="Repository tree">
    <div className="growth-panel panel">
      <div className="panel-head">
        <div><h3>Repository tree</h3><p>Trunk width shows total bytes.</p></div>
        <span className="total">{state.fileCount.toLocaleString()} {state.fileCount === 1 ? "file" : "files"} · {bytes(state.tree.size)}</span>
      </div>
      <div className="growth-canvas">
        <canvas ref={canvas} role="img" aria-label="Animated repository tree. Use the directory buttons to open a branch."
          data-interactive={activePath !== undefined}
          onMouseLeave={() => setHovered(undefined)}
          onMouseMove={(event) => setHovered(branchAt(event))}
          onClick={(event) => {
            const path = branchAt(event);
            if (path === "" && root.files) openDirectory(state.tree);
            else if (path !== undefined) {
              const directory = folders.get(path)?.directory;
              if (directory) openDirectory(directory);
            }
          }}/>
        {!state.fileCount ? <p className="growth-caption">This commit has no files.</p> : null}
        {activePath !== undefined ? <p className="growth-caption">{activePath}</p> : null}
      </div>
    </div>
    <aside className="tree-branches panel" aria-label="Tree branches">
      <h3>Branches</h3>
      <ul>
        {root.files > 0 && <li><button type="button" onClick={() => openDirectory(state.tree)}
          aria-label="Open root files in treemap" data-hovered={hovered === ""}>
          <i aria-hidden="true" style={{background: rootColor}}/>
          <span>Root files<small>{root.files.toLocaleString()} {root.files === 1 ? "file" : "files"}</small></span>
          <span>{bytes(root.size)}</span>
        </button></li>}
        {shownFolders.map(folderButton)}
      </ul>
      {otherFolders.length > 0 && <details>
        <summary>Other folders ({otherFolders.length})</summary>
        <ul>{otherFolders.map(folderButton)}</ul>
      </details>}
      {!state.fileCount && <p className="muted">No branches at this commit.</p>}
    </aside>
  </section>;
}
