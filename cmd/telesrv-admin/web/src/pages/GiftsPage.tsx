import { CheckCircle2, Download, FileJson2, Gem, Layers, Loader2, PackagePlus, Pause, Play, Plus, RefreshCw, Search, ShieldCheck, Upload, X } from "lucide-react";
import lottie from "lottie-web/build/player/lottie_light_canvas";
import { useEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { api, errorMessage } from "../api";
import { ActionButton } from "../components/ActionButton";
import { Alert, Badge, EmptyRow, Metric, PageFrame, QueryPanel } from "../components/ui";
import { useI18n } from "../i18n";
import { formatDate, localInputValue, titleFromFilename, toUnixSeconds } from "../lib/format";
import type { Navigate } from "../routing";
import type { CommandResult, OfficialStarGiftRow, StarGiftRow } from "../types";
import { GiftCollectiblesModal } from "./GiftCollectiblesModal";
import { GiftAttributesModal } from "./GiftAttributesModal";
import { GiftPackModal } from "./GiftPackModal";
import heartAnimation from "../assets/gift-animations/heart.json?raw";
import bearAnimation from "../assets/gift-animations/bear.json?raw";
import boxAnimation from "../assets/gift-animations/box.json?raw";
import cakeAnimation from "../assets/gift-animations/cake.json?raw";
import ringAnimation from "../assets/gift-animations/ring.json?raw";
import trophyAnimation from "../assets/gift-animations/trophy.json?raw";
import roseAnimation from "../assets/gift-animations/rose.json?raw";
import bouquetAnimation from "../assets/gift-animations/bouquet.json?raw";
import diamondAnimation from "../assets/gift-animations/diamond.json?raw";
import rocketAnimation from "../assets/gift-animations/rocket.json?raw";

const giftAnimationPresets = [
  { id: "heart", label: "gifts.preset.heart", animation: heartAnimation },
  { id: "bear", label: "gifts.preset.bear", animation: bearAnimation },
  { id: "box", label: "gifts.preset.box", animation: boxAnimation },
  { id: "cake", label: "gifts.preset.cake", animation: cakeAnimation },
  { id: "ring", label: "gifts.preset.ring", animation: ringAnimation },
  { id: "trophy", label: "gifts.preset.trophy", animation: trophyAnimation },
  { id: "rose", label: "gifts.preset.rose", animation: roseAnimation },
  { id: "bouquet", label: "gifts.preset.bouquet", animation: bouquetAnimation },
  { id: "diamond", label: "gifts.preset.diamond", animation: diamondAnimation },
  { id: "rocket", label: "gifts.preset.rocket", animation: rocketAnimation },
] as const;

type OfficialGiftCategory = "all" | "upgrade" | "craft" | "basic";

// "auction" runs the gift through the timed-round bidding engine; "drop" keeps it
// locked behind a countdown until locked_until_date passes. An auction needs an
// animation of its own, so it is authored on the upload path only; a drop is just a
// release time and applies to a snapshot import as well.
type LifecycleMode = "regular" | "auction" | "drop";

function officialGiftAttributeCount(gift: OfficialStarGiftRow) {
  return gift.model_count + gift.pattern_count + gift.backdrop_count;
}

function formatBytes(value: number | string) {
	const bytes = Number(value);
	if (bytes < 1024) return `${bytes} B`;
	if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
	return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

export function LottiePreview({ giftID, revision, compact = false }: { giftID: string; revision: number; compact?: boolean }) {
  const host = useRef<HTMLDivElement>(null);
  const animation = useRef<ReturnType<typeof lottie.loadAnimation> | null>(null);
  const [playing, setPlaying] = useState(true);
  const [error, setError] = useState("");

  useEffect(() => {
    let cancelled = false;
    api.giftAnimation(giftID).then((data) => {
      if (cancelled || !host.current) return;
      animation.current?.destroy();
      animation.current = lottie.loadAnimation({
        container: host.current,
        renderer: "canvas",
        loop: true,
        autoplay: true,
        animationData: structuredClone(data)
      });
    }).catch((err) => setError(errorMessage(err)));
    return () => {
      cancelled = true;
      animation.current?.destroy();
      animation.current = null;
    };
  }, [giftID, revision]);

  function toggle() {
    if (!animation.current) return;
    if (playing) animation.current.pause();
    else animation.current.play();
    setPlaying(!playing);
  }

  return (
    <div className={`gift-animation-shell ${compact ? "compact" : ""}`}>
      <div className="gift-animation" ref={host}>{error && <span>{error}</span>}</div>
      <button className="gift-play" type="button" onClick={toggle} aria-label={playing ? "Pause" : "Play"}>
        {playing ? <Pause size={14} /> : <Play size={14} />}
      </button>
    </div>
  );
}

function OfficialLottiePreview({ sourceGiftID }: { sourceGiftID: string }) {
  const host = useRef<HTMLDivElement>(null);
  useEffect(() => {
    let cancelled = false;
    let player: ReturnType<typeof lottie.loadAnimation> | null = null;
    api.officialGiftAnimation(sourceGiftID).then((data) => {
      if (cancelled || !host.current) return;
      player = lottie.loadAnimation({ container: host.current, renderer: "canvas", loop: true, autoplay: true, animationData: structuredClone(data) });
    }).catch(() => undefined);
    return () => { cancelled = true; player?.destroy(); };
  }, [sourceGiftID]);
  return <div className="gift-animation-shell"><div className="gift-animation" ref={host} /></div>;
}

export function GiftsPage({ navigate }: { navigate: Navigate }) {
  const { t } = useI18n();
  const [gifts, setGifts] = useState<StarGiftRow[]>([]);
  const [query, setQuery] = useState("");
  const [catalogView, setCatalogView] = useState<"enabled" | "imported">("enabled");
  const [importOpen, setImportOpen] = useState(false);
  const [packOpen, setPackOpen] = useState(false);
  const [bulkOpen, setBulkOpen] = useState(false);
  const [bulkMode, setBulkMode] = useState<"all" | "regular" | "collectible">("all");
  const [bulkBusy, setBulkBusy] = useState(false);
  const [bulkCurrent, setBulkCurrent] = useState("");
  const [bulkDone, setBulkDone] = useState(0);
  const [bulkTotal, setBulkTotal] = useState(0);
  const [bulkImported, setBulkImported] = useState(0);
  const [bulkSkipped, setBulkSkipped] = useState(0);
  const [bulkFailed, setBulkFailed] = useState(0);
  const [bulkError, setBulkError] = useState("");
  const bulkCancelRef = useRef(false);
  const [collectibleGift, setCollectibleGift] = useState<StarGiftRow | null>(null);
  const [poolsGift, setPoolsGift] = useState<StarGiftRow | null>(null);
  const [file, setFile] = useState<File | null>(null);
  const [importSource, setImportSource] = useState<"official" | "file">("official");
  const [officialGifts, setOfficialGifts] = useState<OfficialStarGiftRow[]>([]);
  const [officialQuery, setOfficialQuery] = useState("");
  const [officialCategory, setOfficialCategory] = useState<OfficialGiftCategory>("all");
  const [sourceGiftID, setSourceGiftID] = useState("");
  const [selectedOfficialIDs, setSelectedOfficialIDs] = useState<string[]>([]);
  const [lastOfficialIdx, setLastOfficialIdx] = useState<number | null>(null);
  const [batchProgress, setBatchProgress] = useState<{ done: number; total: number; ok: number; skipped: number; failed: number; current: string } | null>(null);
  const [includeCollectible, setIncludeCollectible] = useState(true);
  const [upgradeStars, setUpgradeStars] = useState("0");
  const [supplyTotal, setSupplyTotal] = useState("0");
  const [slugPrefix, setSlugPrefix] = useState("");
	const [giftID, setGiftID] = useState("0");
  const [title, setTitle] = useState("");
  const [stars, setStars] = useState("50");
  const [convertStars, setConvertStars] = useState("50");
  const [sortOrder, setSortOrder] = useState("0");
  const [lifecycleMode, setLifecycleMode] = useState<LifecycleMode>("regular");
  const [auctionSlug, setAuctionSlug] = useState("");
  const [auctionSupply, setAuctionSupply] = useState("10");
  const [giftsPerRound, setGiftsPerRound] = useState("1");
  const [roundDuration, setRoundDuration] = useState("3600");
  const [auctionStartAt, setAuctionStartAt] = useState("");
  const [unlockAt, setUnlockAt] = useState("");
  // The snapshot path carries its own scheduling state: the mode selector above
  // belongs to the upload form, and an official gift cannot be auctioned here.
  const [officialScheduled, setOfficialScheduled] = useState(false);
  const [officialUnlockAt, setOfficialUnlockAt] = useState(() => localInputValue(3600));
  const [enabled, setEnabled] = useState(true);
  const [supportOnly, setSupportOnly] = useState(false);
  const [premium, setPremium] = useState(false);
  const [birthday, setBirthday] = useState(false);
  const [limit, setLimit] = useState("0");
  const [releasedBy, setReleasedBy] = useState("");
  const [perUserLimit, setPerUserLimit] = useState("0");
  const [reason, setReason] = useState("");
  const [preview, setPreview] = useState<CommandResult | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [importError, setImportError] = useState("");

  async function load() {
    setError("");
    try {
      setGifts((await api.gifts(true)).Gifts ?? []);
    } catch (err) {
      setError(errorMessage(err));
    }
  }

  useEffect(() => { void load(); }, []);

  useEffect(() => {
    if (!importOpen || importSource !== "official" || officialGifts.length > 0) return;
    api.officialGifts().then((value) => setOfficialGifts(value.gifts ?? [])).catch((err) => setImportError(errorMessage(err)));
  }, [importOpen, importSource, officialGifts.length]);

  const selectedOfficial = useMemo(() => officialGifts.find((gift) => gift.source_gift_id === sourceGiftID) ?? null, [officialGifts, sourceGiftID]);
  const officialCategoryCounts = useMemo(() => ({
    all: officialGifts.length,
    upgrade: officialGifts.filter((gift) => gift.can_upgrade).length,
    craft: officialGifts.filter((gift) => gift.can_craft).length,
    basic: officialGifts.filter((gift) => !gift.can_upgrade).length
  }), [officialGifts]);
  const visibleOfficial = useMemo(() => {
    const normalized = officialQuery.trim().toLowerCase();
    return officialGifts.filter((gift) => {
      const categoryMatches = officialCategory === "all" ||
        (officialCategory === "upgrade" && gift.can_upgrade) ||
        (officialCategory === "craft" && gift.can_craft) ||
        (officialCategory === "basic" && !gift.can_upgrade);
      return categoryMatches && (!normalized || gift.source_gift_id.includes(normalized) || gift.title.toLowerCase().includes(normalized));
    });
  }, [officialGifts, officialQuery, officialCategory]);

  const auctionRounds = useMemo(() => {
    const supply = Number(auctionSupply);
    const perRound = Number(giftsPerRound);
    if (!(supply > 0) || !(perRound > 0)) return 0;
    return Math.ceil(supply / perRound);
  }, [auctionSupply, giftsPerRound]);

  const catalogGifts = useMemo(() => gifts.filter((gift) => catalogView === "imported" || gift.Enabled), [gifts, catalogView]);

  const visibleGifts = useMemo(() => {
    const normalized = query.trim().toLowerCase();
    return catalogGifts.filter((gift) =>
      (!normalized || String(gift.GiftID).includes(normalized) ||
        gift.Title.toLowerCase().includes(normalized) ||
        gift.SourceFormat.toLowerCase().includes(normalized))
    );
  }, [catalogGifts, query]);

  // Mirrors domain.StarGiftCatalogWrite.ValidateLifecycleAuthoring so the operator
  // sees the problem before the upload round-trip. Only the keys belonging to the
  // selected mode are sent — the server rejects auction fields on a plain gift.
  function lifecyclePayload() {
    const now = Math.floor(Date.now() / 1000);
    if (lifecycleMode === "auction") {
      const supply = Number(auctionSupply);
      const perRound = Number(giftsPerRound);
      const duration = Number(roundDuration);
      const startDate = toUnixSeconds(auctionStartAt);
      if (!auctionSlug.trim()) throw new Error(t("gifts.lifecycle.slugRequired"));
      if (!(supply > 0)) throw new Error(t("gifts.lifecycle.supplyRequired"));
      if (!(perRound > 0)) throw new Error(t("gifts.lifecycle.perRoundRequired"));
      if (perRound > supply) throw new Error(t("gifts.lifecycle.perRoundTooLarge"));
      if (!(duration > 0)) throw new Error(t("gifts.lifecycle.roundDurationRequired"));
      if (startDate !== 0 && startDate < now) throw new Error(t("gifts.lifecycle.startPast"));
      return {
        auction: true,
        auction_slug: auctionSlug.trim().toLowerCase(),
        availability_total: supply,
        gifts_per_round: perRound,
        auction_round_duration: duration,
        auction_start_date: startDate
      };
    }
    if (lifecycleMode === "drop") {
      const unlock = toUnixSeconds(unlockAt);
      if (unlock <= now) throw new Error(t("gifts.lifecycle.unlockRequired"));
      return { locked_until_date: unlock };
    }
    return {};
  }

  function uploadForm(confirm: boolean, commandID = "") {
    if (!file) throw new Error(t("gifts.fileRequired"));
    const form = new FormData();
    form.set("metadata", JSON.stringify({
      command_id: commandID,
      reason: reason.trim() || "mtpsrv gift import",
      confirm,
			gift_id: giftID,
			title: title.trim(),
			stars,
			convert_stars: convertStars,
      enabled,
      support_only: supportOnly,
      require_premium: premium,
      birthday: birthday,
      availability_total: Number(limit),
      released_by_peer: releasedBy.trim(),
      per_user_total: Number(perUserLimit),
      sort_order: Number(sortOrder),
      ...lifecyclePayload()
    }));
    form.set("file", file, file.name);
    return form;
  }

  function officialPayload(confirm: boolean, commandID = "") {
    if (!sourceGiftID) throw new Error(t("gifts.officialRequired"));
    let lockedUntil = 0;
    if (officialScheduled) {
      lockedUntil = toUnixSeconds(officialUnlockAt);
      if (lockedUntil <= Math.floor(Date.now() / 1000)) throw new Error(t("gifts.lifecycle.unlockRequired"));
    }
    return {
		command_id: commandID, reason: reason.trim() || "mtpsrv official gift import", confirm,
		source_gift_id: sourceGiftID, gift_id: giftID, title: title.trim(),
		stars, convert_stars: convertStars, enabled, support_only: supportOnly,
		require_premium: premium,
		birthday: birthday,
		availability_total: Number(limit),
		released_by_peer: releasedBy.trim(),
		per_user_total: Number(perUserLimit),
		sort_order: Number(sortOrder),
		include_collectible: includeCollectible, upgrade_stars: upgradeStars,
		supply_total: includeCollectible ? Number(supplyTotal) : 0, slug_prefix: slugPrefix.trim().toLowerCase(),
		locked_until_date: lockedUntil
	};
  }

  function chooseOfficial(gift: OfficialStarGiftRow, index?: number, event?: React.MouseEvent) {
    const id = gift.source_gift_id;
    const isMulti = Boolean(event?.shiftKey || event?.ctrlKey || event?.metaKey);

    if (typeof index === "number") {
      setLastOfficialIdx(index);
      let nextIDs: string[];
      if (isMulti) {
        // Shift+click / Ctrl+click toggles ONLY this single gift without wiping others or adding extra neighbors.
        nextIDs = selectedOfficialIDs.includes(id)
          ? selectedOfficialIDs.filter((item) => item !== id)
          : [...selectedOfficialIDs, id];
      } else if (selectedOfficialIDs.includes(id)) {
        // Clicking an already-selected gift removes only that gift from the selection.
        nextIDs = selectedOfficialIDs.filter((item) => item !== id);
      } else {
        nextIDs = [id];
      }
      setSelectedOfficialIDs(nextIDs);

      // Keep form fields synced to the clicked gift (if still selected) or the last remaining selected gift.
      const focusID = nextIDs.includes(id) ? id : (nextIDs[nextIDs.length - 1] ?? "");
      const focusGift = focusID ? (officialGifts.find((g) => g.source_gift_id === focusID) ?? gift) : null;
      if (!focusGift) {
        setSourceGiftID("");
        setPreview(null);
        return;
      }
      setSourceGiftID(focusGift.source_gift_id);
      setTitle(focusGift.title || t("gifts.officialUnnamed", { id: focusGift.source_gift_id }));
      setLimit(focusGift.limited && focusGift.availability_total > 0 ? String(focusGift.availability_total) : "0");
      setStars(String(focusGift.stars));
      setConvertStars(String(focusGift.convert_stars));
      setIncludeCollectible(focusGift.can_upgrade);
      setUpgradeStars(focusGift.upgrade_stars);
      setSupplyTotal(String(focusGift.can_upgrade ? (focusGift.availability_total > 0 ? focusGift.availability_total : Math.max(focusGift.upgrade_variants, 1)) : 0));
      setSlugPrefix(`official-${focusGift.source_gift_id}`);
      setPreview(null);
      return;
    }

    setSourceGiftID(id);
    setSelectedOfficialIDs([id]);
    setTitle(gift.title || t("gifts.officialUnnamed", { id }));
    setLimit(gift.limited && gift.availability_total > 0 ? String(gift.availability_total) : "0");
    setStars(String(gift.stars));
    setConvertStars(String(gift.convert_stars));
    setIncludeCollectible(gift.can_upgrade);
    setUpgradeStars(gift.upgrade_stars);
    setSupplyTotal(String(gift.can_upgrade ? (gift.availability_total > 0 ? gift.availability_total : Math.max(gift.upgrade_variants, 1)) : 0));
    setSlugPrefix(`official-${id}`);
    setPreview(null);
  }

  async function directImport() {
    setBusy(true);
    setImportError("");
    setBatchProgress(null);
    try {
      if (importSource === "official" && selectedOfficialIDs.length > 1) {
        const map = new Map(officialGifts.map((g) => [g.source_gift_id, g]));
        const targets = selectedOfficialIDs.map((id) => map.get(id)).filter((g): g is OfficialStarGiftRow => Boolean(g));
        let ok = 0;
        let skipped = 0;
        let failed = 0;
        setBatchProgress({ done: 0, total: targets.length, ok: 0, skipped: 0, failed: 0, current: "" });
        for (let i = 0; i < targets.length; i++) {
          const item = targets[i];
          const gTitle = item.title?.trim() || `Gift #${item.source_gift_id.slice(-5)}`;
          setBatchProgress({ done: i, total: targets.length, ok, skipped, failed, current: gTitle });
          const includeCol = item.can_upgrade && includeCollectible;
          const supply = item.availability_total > 0 ? item.availability_total : (item.upgrade_variants > 0 ? item.upgrade_variants : 500);
          const starsNum = Number(item.stars || "15");
          let convertNum = Number(item.convert_stars || "0");
          if (convertNum < 0 || convertNum > starsNum) convertNum = Math.floor(starsNum * 0.85);
          try {
            await api.importOfficialGift({
              command_id: `mtpsrv-shift-v1-${item.source_gift_id}-${Date.now()}`,
              reason: reason.trim() || `Batch import official gift ${gTitle}`,
              confirm: true,
              source_gift_id: item.source_gift_id,
              gift_id: "0",
              title: gTitle,
              stars: String(starsNum),
              convert_stars: String(convertNum),
              limited: item.limited,
              availability_total: item.limited ? supply : 0,
              enabled,
              support_only: supportOnly,
              require_premium: premium,
              birthday,
              sort_order: Number(sortOrder) || i + 1,
              include_collectible: includeCol,
              ...(includeCol ? { supply_total: supply, slug_prefix: `official-${item.source_gift_id}` } : {})
            });
            ok++;
          } catch (err) {
            const msg = errorMessage(err);
            if (msg.toLowerCase().includes("conflict") || msg.toLowerCase().includes("already")) {
              skipped++;
            } else {
              failed++;
              setImportError(`${gTitle}: ${msg}`);
            }
          }
          setBatchProgress({ done: i + 1, total: targets.length, ok, skipped, failed, current: gTitle });
        }
        await load();
        if (failed === 0) {
          setSelectedOfficialIDs([]);
          setImportOpen(false);
        }
        return;
      }
      const cmdID = `mtpsrv-import-${Date.now()}`;
      if (importSource === "official") await api.importOfficialGift(officialPayload(true, cmdID));
      else await api.importGift(uploadForm(true, cmdID));
      setPreview(null); setFile(null); setGiftID("0"); setTitle(""); setSourceGiftID(""); setSelectedOfficialIDs([]);
      await load();
      setImportOpen(false);
    } catch (err) {
      setImportError(errorMessage(err));
    } finally { setBusy(false); }
  }

  function startImport() {
	setGiftID("0"); setTitle(""); setStars("50"); setConvertStars("50"); setSortOrder("0");
    setEnabled(true); setSupportOnly(false); setPremium(false); setBirthday(false); setLimit("0"); setReleasedBy(""); setPerUserLimit("0"); setReason(""); setFile(null); setPreview(null); setImportError("");
    setImportSource("official"); setSourceGiftID(""); setOfficialQuery(""); setOfficialCategory("all"); setImportOpen(true);
  }

  function startRevision(gift: StarGiftRow) {
    setGiftID(gift.GiftID); setTitle(gift.Title); setStars(String(gift.Stars));
    setConvertStars(String(gift.ConvertStars)); setSortOrder(String(gift.SortOrder)); setEnabled(gift.Enabled);
    setLimit("0"); setReleasedBy(""); setPerUserLimit("0"); setPremium(false); setBirthday(false);
    setReason(""); setFile(null); setPreview(null); setImportError("");
    setImportSource("official"); setSourceGiftID(""); setOfficialQuery(""); setOfficialCategory("all"); setImportOpen(true);
  }

  async function runBulkOfficialImport() {
    setBulkBusy(true);
    setBulkError("");
    setBulkDone(0);
    setBulkImported(0);
    setBulkSkipped(0);
    setBulkFailed(0);
    setBulkCurrent("");
    bulkCancelRef.current = false;
    try {
      const list = officialGifts.length > 0 ? officialGifts : ((await api.officialGifts()).gifts ?? []);
      if (officialGifts.length === 0) setOfficialGifts(list);
      const targets = list.filter((item) => {
        if (bulkMode === "regular") return !item.limited;
        if (bulkMode === "collectible") return item.can_upgrade;
        return true;
      });
      setBulkTotal(targets.length);
      let importedCount = 0;
      let skippedCount = 0;
      let failedCount = 0;
      for (let i = 0; i < targets.length; i++) {
        if (bulkCancelRef.current) break;
        const item = targets[i];
        const title = item.title?.trim() || `Gift #${item.source_gift_id.slice(-5)}`;
        setBulkCurrent(title);
        const includeCol = item.can_upgrade && bulkMode !== "regular";
        const supply = item.availability_total > 0 ? item.availability_total : (item.upgrade_variants > 0 ? item.upgrade_variants : 500);
        const starsNum = Number(item.stars || "15");
        let convertNum = Number(item.convert_stars || "0");
        if (convertNum < 0 || convertNum > starsNum) convertNum = Math.floor(starsNum * 0.85);
        try {
          await api.importOfficialGift({
            command_id: `mtpsrv-ui-bulk-v1-${item.source_gift_id}`,
            reason: `Bulk import official gift ${title}`,
            confirm: true,
            source_gift_id: item.source_gift_id,
            gift_id: "0",
            title,
            stars: String(starsNum),
            convert_stars: String(convertNum),
            limited: item.limited,
            availability_total: item.limited ? supply : 0,
            enabled: true,
            sort_order: i + 1,
            include_collectible: includeCol,
            ...(includeCol ? { supply_total: supply, slug_prefix: `official-${item.source_gift_id}` } : {})
          });
          importedCount++;
          setBulkImported(importedCount);
        } catch (err) {
          const msg = errorMessage(err);
          if (msg.toLowerCase().includes("conflict") || msg.toLowerCase().includes("already")) {
            skippedCount++;
            setBulkSkipped(skippedCount);
          } else {
            failedCount++;
            setBulkFailed(failedCount);
            setBulkError(`${title}: ${msg}`);
          }
        }
        setBulkDone(i + 1);
      }
      await load();
    } catch (err) {
      setBulkError(errorMessage(err));
    } finally {
      setBulkBusy(false);
      setBulkCurrent("");
    }
  }

  return (
    <PageFrame title={t("gifts.pageTitle")} eyebrow={t("gifts.eyebrow")} actions={<>
      <button className="btn" type="button" onClick={() => load()} disabled={busy || bulkBusy}><RefreshCw size={15} /> {t("common.refresh")}</button>
      <button className="btn" type="button" onClick={() => setBulkOpen((v) => !v)} disabled={busy}><Download size={15} /> Импорт всех (giftfetch)</button>
      <button className="btn" type="button" onClick={() => setPackOpen(true)}><PackagePlus size={15} /> {t("gifts.pack.title")}</button>
      <button className="btn primary" type="button" onClick={startImport}><Plus size={15} /> {t("gifts.add")}</button>
    </>}>
      {error && <Alert>{error}</Alert>}
      {bulkOpen && (
        <section className="mtpsrv-quick-card">
          <div className="toolbar" style={{ justifyContent: "space-between", flexWrap: "wrap", gap: 10 }}>
            <div>
              <strong>Массовый импорт официальных подарков Telegram (giftfetch)</strong>
              <div className="entity-subtitle">Читает локальный снапшот data/official-gifts (151 подарок, 124 NFT-коллекции, все модели/паттерны/фоны)</div>
            </div>
            <button className="icon-btn" type="button" onClick={() => setBulkOpen(false)} disabled={bulkBusy} aria-label="Close"><X size={15} /></button>
          </div>
          <div className="toolbar" style={{ flexWrap: "wrap", gap: 10 }}>
            <label className="field-inline">
              <span>Набор</span>
              <select value={bulkMode} onChange={(e) => setBulkMode(e.target.value as "all" | "regular" | "collectible")} disabled={bulkBusy}>
                <option value="all">Все 151 подарков (обычные + NFT-коллекции)</option>
                <option value="regular">Только 11 обычных (безлимитных)</option>
                <option value="collectible">Только 124 коллекционных (с апгрейдом в NFT)</option>
              </select>
            </label>
            {!bulkBusy ? (
              <button className="btn primary icon-text" type="button" onClick={() => void runBulkOfficialImport()}>
                <Download size={15} /> Запустить импорт
              </button>
            ) : (
              <button className="btn danger icon-text" type="button" onClick={() => { bulkCancelRef.current = true; }}>
                <X size={15} /> Остановить
              </button>
            )}
          </div>
          {(bulkTotal > 0 || bulkBusy) && (
            <div style={{ display: "flex", flexDirection: "column", gap: 8 }}>
              <div className="mtpsrv-progress-track">
                <div className="mtpsrv-progress-fill" style={{ width: `${bulkTotal > 0 ? Math.round((bulkDone / bulkTotal) * 100) : 0}%` }} />
              </div>
              <div className="toolbar" style={{ justifyContent: "space-between", fontSize: 12 }}>
                <span>{bulkBusy ? `Импортируется: ${bulkCurrent || "..."}` : "Импорт завершён"}</span>
                <span className="mono">{bulkDone}/{bulkTotal} · OK: {bulkImported} · Пропущено: {bulkSkipped} · Ошибок: {bulkFailed}</span>
              </div>
            </div>
          )}
          {bulkError && <Alert>{bulkError}</Alert>}
        </section>
      )}
      <div className="metric-row gift-metrics">
        <Metric label={t("gifts.total")} value={String(catalogGifts.length)} />
        <Metric label={t("gifts.enabled")} value={String(gifts.filter((gift) => gift.Enabled).length)} tone="good" />
		<Metric label={t("gifts.received")} value={catalogGifts.reduce((sum, gift) => sum + BigInt(gift.ReceivedCount), 0n).toString()} />
        <Metric label={t("gifts.formats")} value="TGS / Lottie" />
      </div>
      <QueryPanel>
        <div className="toolbar">
          <label>
            <select aria-label={t("gifts.catalogView")} value={catalogView} onChange={(event) => setCatalogView(event.target.value as "enabled" | "imported")}>
              <option value="enabled">{t("gifts.enabledCatalog")}</option>
              <option value="imported">{t("gifts.allImported")}</option>
            </select>
          </label>
          <label className="searchbox"><Search size={15} /><input value={query} onChange={(event) => setQuery(event.target.value)} placeholder={t("gifts.searchPlaceholder")} /></label>
          <span className="gift-list-summary">{t("gifts.listSummary", { shown: visibleGifts.length, total: catalogGifts.length })}</span>
        </div>
      </QueryPanel>
      <div className="table-wrap gift-table-wrap">
        <table className="data-table gift-table">
          <thead><tr><th>{t("gifts.animation")}</th><th>{t("gifts.idRevision")}</th><th>{t("gifts.title")}</th><th>{t("gifts.price")}</th><th>{t("gifts.source")}</th><th>{t("gifts.received")}</th><th>{t("common.status")}</th><th>{t("common.updatedAt")}</th><th>{t("common.actions")}</th></tr></thead>
          <tbody>
            {visibleGifts.map((gift) => (
              <tr className={gift.Enabled ? "" : "gift-row-disabled"} key={gift.GiftID}>
                <td><LottiePreview giftID={gift.GiftID} revision={gift.Revision} compact /></td>
                <td className="mono">{gift.GiftID} / {gift.Revision}</td>
                <td><strong className="gift-table-title">{gift.Title || `Gift #${gift.GiftID}`}</strong><span className="gift-sort-order">{t("gifts.sortOrder")}: {gift.SortOrder}</span></td>
                <td><strong className="gift-table-price">⭐ {gift.Stars}</strong><span className="gift-convert-price">→ {gift.ConvertStars}</span>{gift.Limited && <span className="gift-limited-badge">{t("gifts.limited.badge", { remains: gift.AvailabilityRemains, total: gift.AvailabilityTotal })}</span>}</td>
                <td><Badge>{gift.SourceFormat}</Badge><span className="gift-source-size">{formatBytes(gift.AnimationSize)}</span></td>
                <td>{gift.ReceivedCount}</td>
                <td><Badge tone={gift.Enabled ? "good" : "neutral"}>{gift.Enabled ? t("common.enabled") : t("common.disabled")}</Badge></td>
                <td>{formatDate(gift.UpdatedAt)}</td>
                <td><div className="gift-table-actions"><button className="btn compact-btn collectible-button" type="button" onClick={() => setCollectibleGift(gift)}><Gem size={13} />{t("collectibles.manage")}</button><button className="btn compact-btn" type="button" onClick={() => setPoolsGift(gift)}><Layers size={13} />{t("gifts.pools")}</button><button className="btn compact-btn" type="button" onClick={() => startRevision(gift)}>{t("gifts.replace")}</button><ActionButton compact tone="neutral" label={gift.Enabled ? t("gifts.disable") : t("gifts.enable")} path="/api/actions/set-gift-enabled" payload={() => ({ gift_id: gift.GiftID, enabled: !gift.Enabled })} onDone={() => void load()} /></div></td>
              </tr>
            ))}
            {visibleGifts.length === 0 && <EmptyRow colSpan={9} />}
          </tbody>
        </table>
      </div>

      {importOpen && createPortal(
        <div className="modal-backdrop" role="presentation">
			<section className="modal command-modal gift-import-modal" role="dialog" aria-modal="true" aria-label={giftID !== "0" ? t("gifts.newRevision", { id: giftID }) : t("gifts.importTitle")}>
            <div className="modal-head">
				<div><div className="eyebrow">{t("gifts.importEyebrow")}</div><h2>{giftID !== "0" ? t("gifts.newRevision", { id: giftID }) : t("gifts.importTitle")}</h2></div>
              <button className="icon-btn" type="button" onClick={() => setImportOpen(false)} disabled={busy} aria-label={t("action.close")}><X size={15} /></button>
            </div>
            <div className="command-body gift-import-modal-body">
              <div className="gift-source-tabs">
                <button className={`btn ${importSource === "official" ? "primary" : ""}`} type="button" onClick={() => { setImportSource("official"); setPreview(null); }}>{t("gifts.officialSource")}</button>
                <button className={`btn ${importSource === "file" ? "primary" : ""}`} type="button" onClick={() => { setImportSource("file"); setPreview(null); }}>{t("gifts.fileSource")}</button>
              </div>
              {importSource === "official" ? <section className="official-gift-picker">
                <div className="gift-import-note">
                  <span>Зажмите <strong>Shift + клик</strong> (или Ctrl + клик), чтобы выделить сразу много подарков из giftfetch и выложить их разом в каталог!</span>
                  <div className="gift-format-chips">
                    <span>Выбрано: {selectedOfficialIDs.length}</span>
                    <span>Всего: {officialGifts.length}</span>
                  </div>
                </div>
                <div className="official-gift-tools">
                  <label className="searchbox"><Search size={15} /><input value={officialQuery} onChange={(e) => setOfficialQuery(e.target.value)} placeholder={t("gifts.officialSearch")} /></label>
                  <div style={{ display: "flex", gap: 6, flexWrap: "wrap" }}>
                    <button type="button" className="btn compact-btn" onClick={() => setSelectedOfficialIDs(visibleOfficial.map((g) => g.source_gift_id))}>
                      Выбрать все ({visibleOfficial.length})
                    </button>
                    {selectedOfficialIDs.length > 0 && (
                      <button type="button" className="btn compact-btn ghost" onClick={() => { setSelectedOfficialIDs([]); setSourceGiftID(""); setLastOfficialIdx(null); }}>
                        Сбросить
                      </button>
                    )}
                  </div>
                </div>
                <div className="official-gift-categories" role="group" aria-label={t("gifts.officialCategoryLabel")}>
                  {(["all", "upgrade", "craft", "basic"] as const).map((category) => (
                    <button key={category} className={officialCategory === category ? "active" : ""} type="button"
                      aria-pressed={officialCategory === category} onClick={() => setOfficialCategory(category)}>
                      {t(`gifts.officialCategory.${category}`)}<span>{officialCategoryCounts[category]}</span>
                    </button>
                  ))}
                </div>
                <div className="official-gift-list" role="listbox" aria-multiselectable="true" aria-label={t("gifts.officialSelect")}>
                  {visibleOfficial.map((gift, idx) => {
                    const selected = selectedOfficialIDs.includes(gift.source_gift_id);
                    return <button key={gift.source_gift_id} className={`official-gift-option ${selected ? "selected" : ""}`}
                      type="button" role="option" aria-selected={selected} onClick={(e) => chooseOfficial(gift, idx, e)}>
                      <span className="official-gift-option-head">
                        <strong>{selected ? "☑ " : "☐ "}{gift.title || t("gifts.officialUnnamed", { id: gift.source_gift_id })}</strong>
                        <span className="mono">#{gift.source_gift_id}</span>
                      </span>
                      <span className="official-gift-option-meta">
                        <span>⭐ {gift.stars}</span>
                        <span>{t("gifts.officialAttributes", { count: officialGiftAttributeCount(gift) })}</span>
                      </span>
                      <span className="official-gift-capabilities">
                        <span className={gift.can_upgrade ? "yes" : "no"}>{gift.can_upgrade ? t("gifts.canUpgrade") : t("gifts.cannotUpgrade")}</span>
                        <span className={gift.can_craft ? "craft" : "no"}>{gift.can_craft ? t("gifts.canCraft") : t("gifts.cannotCraft")}</span>
                      </span>
                    </button>;
                  })}
                  {visibleOfficial.length === 0 && <div className="official-gift-empty">{t("gifts.officialEmpty")}</div>}
                </div>
                {selectedOfficial && <div className="official-gift-selected">
                  <OfficialLottiePreview sourceGiftID={selectedOfficial.source_gift_id} />
                  <div><strong>{selectedOfficial.title || t("gifts.officialUnnamed", { id: selectedOfficial.source_gift_id })}</strong><span className="mono">{selectedOfficial.source_gift_id}</span><small>{selectedOfficial.model_count} {t("collectibles.models")} · {selectedOfficial.pattern_count} {t("collectibles.patterns")} · {selectedOfficial.backdrop_count} {t("collectibles.backdrops")}</small><span className="official-gift-capabilities"><span className={selectedOfficial.can_upgrade ? "yes" : "no"}>{selectedOfficial.can_upgrade ? t("gifts.canUpgrade") : t("gifts.cannotUpgrade")}</span><span className={selectedOfficial.can_craft ? "craft" : "no"}>{selectedOfficial.can_craft ? t("gifts.canCraft") : t("gifts.cannotCraft")}</span></span></div>
                </div>}
                {selectedOfficial?.can_upgrade && <>
                  <label className="gift-switch"><input type="checkbox" checked={includeCollectible} onChange={(e) => { setIncludeCollectible(e.target.checked); setPreview(null); }} /><span className="gift-switch-track" aria-hidden="true"><span /></span><span>{t("gifts.includeCollectible")}</span></label>
                  {includeCollectible && <div className="gift-fields-grid">
                    <label><span>{t("collectibles.upgradeStars")}</span><input type="number" min="0" value={upgradeStars} onChange={(e) => { setUpgradeStars(e.target.value); setPreview(null); }} /></label>
                    <label><span>{t("collectibles.supply")}</span><input type="number" min="1" value={supplyTotal} onChange={(e) => { setSupplyTotal(e.target.value); setPreview(null); }} /></label>
                    <label><span>{t("collectibles.slug")}</span><input value={slugPrefix} maxLength={48} onChange={(e) => { setSlugPrefix(e.target.value.toLowerCase()); setPreview(null); }} /></label>
                  </div>}
                  {includeCollectible && <div className="gift-import-note"><span>{t("gifts.officialSupplyHint")}</span></div>}
                </>}
              </section> : <>
                <div className="gift-import-note"><span>{t("gifts.importHint")}</span><div className="gift-format-chips" aria-label={t("gifts.formats")}><span>TGS</span><span>Lottie JSON</span></div></div>
                <div>
                  <span className="gift-field-label">{t("gifts.preset.choose")}</span>
                  <div className="gift-animation-presets" role="group" aria-label={t("gifts.preset.choose")}>
                    {giftAnimationPresets.map(({ id, label, animation }) => (
                      <button key={id} type="button" className="btn" onClick={() => {
                        setFile(new File([animation], `${id}.json`, { type: "application/json" }));
                        setPreview(null);
                        if (!title) setTitle(t(label));
                      }}>{t(label)}</button>
                    ))}
                  </div>
                </div>
                <label className={`gift-file-picker ${file ? "has-file" : ""}`}>
                  <input type="file" accept=".tgs,.json,.lottie,application/json,application/x-tgsticker" onChange={(e) => {
                    const next = e.target.files?.[0] ?? null;
                    e.target.value = "";
                    setFile(next);
                    setPreview(null);
                    if (next && !title) setTitle(titleFromFilename(next.name));
                  }} />
                  <span className="gift-file-icon"><FileJson2 size={22} /></span>
                  <span className="gift-file-copy"><span className="gift-field-label">{t("gifts.animation")}</span><strong>{file ? file.name : t("gifts.filePrompt")}</strong><small>{file ? formatBytes(file.size) : t("gifts.fileHint")}</small></span>
                  <span className="gift-file-action">{file ? t("gifts.changeFile") : t("gifts.chooseFile")}</span>
                </label>
              </>}
              <div className="gift-fields-grid">
                <label><span>{t("gifts.title")}</span><input value={title} maxLength={128} placeholder={t("gifts.titlePlaceholder")} onChange={(e) => { setTitle(e.target.value); setPreview(null); }} /></label>
                <label><span>{t("gifts.stars")}</span><input type="number" min="1" value={stars} onChange={(e) => { setStars(e.target.value); setPreview(null); }} /></label>
                <label><span>{t("gifts.convertStars")}</span><input type="number" min="0" value={convertStars} onChange={(e) => { setConvertStars(e.target.value); setPreview(null); }} /></label>
                <label><span>{t("gifts.sortOrder")}</span><input type="number" value={sortOrder} onChange={(e) => { setSortOrder(e.target.value); setPreview(null); }} /></label>
                <label><span>{t("gifts.limit")}</span><input type="number" min="0" value={limit} onChange={(e) => { setLimit(e.target.value); setPreview(null); }} /></label>
                <label><span>{t("gifts.releasedBy")}</span><input value={releasedBy} placeholder="@durov" maxLength={128} onChange={(e) => { setReleasedBy(e.target.value); setPreview(null); }} /></label>
                <label><span>{t("gifts.perUserLimit")}</span><input type="number" min="0" value={perUserLimit} onChange={(e) => { setPerUserLimit(e.target.value); setPreview(null); }} /></label>
              </div>
              <label className="gift-switch"><input type="checkbox" checked={premium} onChange={(e) => { setPremium(e.target.checked); setPreview(null); }} /><span className="gift-switch-track" aria-hidden="true"><span /></span><span>{t("gifts.premium")}</span></label>
              <label className="gift-switch"><input type="checkbox" checked={birthday} onChange={(e) => { setBirthday(e.target.checked); setPreview(null); }} /><span className="gift-switch-track" aria-hidden="true"><span /></span><span>{t("gifts.birthday")}</span></label>
              {importSource === "file" ? <section className="gift-lifecycle">
                <span className="gift-field-label">{t("gifts.lifecycle.label")}</span>
                <div className="gift-source-tabs" role="group" aria-label={t("gifts.lifecycle.label")}>
                  {(["regular", "auction", "drop"] as const).map((mode) => (
                    <button key={mode} className={`btn ${lifecycleMode === mode ? "primary" : ""}`} type="button"
                      aria-pressed={lifecycleMode === mode} onClick={() => { setLifecycleMode(mode); setPreview(null); }}>
                      {t(`gifts.lifecycle.${mode}`)}
                    </button>
                  ))}
                </div>
                <div className="gift-import-note"><span>{lifecycleMode === "auction" ? t("gifts.lifecycle.hintAuction") : lifecycleMode === "drop" ? t("gifts.lifecycle.hintDrop") : t("gifts.lifecycle.hintRegular")}</span></div>
                {lifecycleMode === "auction" && <>
                  <div className="gift-fields-grid">
                    <label><span>{t("gifts.auction.slug")}</span><input value={auctionSlug} maxLength={48} placeholder={t("gifts.auction.slugPlaceholder")} onChange={(e) => { setAuctionSlug(e.target.value.toLowerCase()); setPreview(null); }} /></label>
                    <label><span>{t("gifts.auction.supply")}</span><input type="number" min="1" value={auctionSupply} onChange={(e) => { setAuctionSupply(e.target.value); setPreview(null); }} /></label>
                    <label><span>{t("gifts.auction.perRound")}</span><input type="number" min="1" value={giftsPerRound} onChange={(e) => { setGiftsPerRound(e.target.value); setPreview(null); }} /></label>
                    <label><span>{t("gifts.auction.roundDuration")}</span><input type="number" min="1" value={roundDuration} onChange={(e) => { setRoundDuration(e.target.value); setPreview(null); }} /></label>
                    <label><span>{t("gifts.auction.startAt")}</span><input type="datetime-local" value={auctionStartAt} onChange={(e) => { setAuctionStartAt(e.target.value); setPreview(null); }} /></label>
                  </div>
                  {auctionRounds > 0 && <div className="gift-import-note"><span>{t("gifts.auction.plan", { rounds: auctionRounds, perRound: Number(giftsPerRound), minutes: Math.max(1, Math.round(Number(roundDuration) / 60)) })}</span></div>}
                </>}
                {lifecycleMode === "drop" && <div className="gift-fields-grid">
                  <label><span>{t("gifts.drop.unlockAt")}</span><input type="datetime-local" value={unlockAt} onChange={(e) => { setUnlockAt(e.target.value); setPreview(null); }} /></label>
                </div>}
              </section> : <section className="gift-lifecycle">
                <span className="gift-field-label">{t("gifts.lifecycle.label")}</span>
                <div className="gift-import-note"><span>{t("gifts.lifecycle.auctionFileOnly")}</span></div>
                <label className="gift-switch"><input type="checkbox" checked={officialScheduled} onChange={(e) => { setOfficialScheduled(e.target.checked); setPreview(null); }} /><span className="gift-switch-track" aria-hidden="true"><span /></span><span>{t("gifts.drop.schedule")}</span></label>
                {officialScheduled && <>
                  <div className="gift-import-note"><span>{t("gifts.lifecycle.hintDrop")}</span></div>
                  <div className="gift-fields-grid">
                    <label><span>{t("gifts.drop.unlockAt")}</span><input type="datetime-local" value={officialUnlockAt} onChange={(e) => { setOfficialUnlockAt(e.target.value); setPreview(null); }} /></label>
                  </div>
                </>}
              </section>}
              <label className="gift-reason-field"><span>Комментарий (необязательно)</span><input value={reason} placeholder="По умолчанию: mtpsrv gift import" onChange={(e) => setReason(e.target.value)} /></label>
              <label className="gift-switch"><input type="checkbox" checked={enabled} onChange={(e) => { setEnabled(e.target.checked); setPreview(null); }} /><span className="gift-switch-track" aria-hidden="true"><span /></span><span>{t("gifts.enableAfterImport")}</span></label>
              <label className="gift-switch"><input type="checkbox" checked={supportOnly} onChange={(e) => { setSupportOnly(e.target.checked); setPreview(null); }} /><span className="gift-switch-track" aria-hidden="true"><span /></span><span>{t("gifts.supportOnly")}</span></label>
              {batchProgress && (
                <div style={{ display: "flex", flexDirection: "column", gap: 6 }}>
                  <div className="mtpsrv-progress-track">
                    <div className="mtpsrv-progress-fill" style={{ width: `${batchProgress.total > 0 ? Math.round((batchProgress.done / batchProgress.total) * 100) : 0}%` }} />
                  </div>
                  <div className="toolbar" style={{ justifyContent: "space-between", fontSize: 12 }}>
                    <span>{busy ? `Выкладывается: ${batchProgress.current}` : "Готово"}</span>
                    <span className="mono">{batchProgress.done}/{batchProgress.total} · OK: {batchProgress.ok} · Пропущено: {batchProgress.skipped} · Ошибок: {batchProgress.failed}</span>
                  </div>
                </div>
              )}
              {importError && <Alert>{importError}</Alert>}
            </div>
            <div className="modal-actions">
              <button className="btn" type="button" onClick={() => setImportOpen(false)} disabled={busy}>{t("common.close")}</button>
              <button
                className="btn primary icon-text"
                type="button"
                onClick={() => void directImport()}
                disabled={busy || (importSource === "official" ? (selectedOfficialIDs.length === 0 && !sourceGiftID) : !file)}
              >
                {busy ? <Loader2 className="spin" size={15} /> : <Upload size={15} />}
                {importSource === "official" && selectedOfficialIDs.length > 1
                  ? `Выложить выбранные (${selectedOfficialIDs.length}) в каталог`
                  : "Выложить в каталог"}
              </button>
            </div>
          </section>
        </div>,
        document.body
      )}
      {collectibleGift && <GiftCollectiblesModal gift={collectibleGift} onClose={() => setCollectibleGift(null)} onPublished={() => void load()} />}
      {poolsGift && <GiftAttributesModal giftID={poolsGift.GiftID} title={poolsGift.Title || `Gift #${poolsGift.GiftID}`} onClose={() => setPoolsGift(null)} />}
      {packOpen && <GiftPackModal onClose={() => setPackOpen(false)} onImported={() => void load()} />}
    </PageFrame>
  );
}
