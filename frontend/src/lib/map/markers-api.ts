import { createClient } from "@/lib/supabase/client";
import { type DropMarker, parseMarkerRow } from "./markers";

// 光の粒を supabase-js で全件読む（docs/pages/map.md）。
// RLS で、ログイン済みの利用者に寿命が残っている粒だけが返る（docs/db.md）。
// 失敗しても投げずに null を返す（地図は粒なしで使える）。エラーの詳細は console に出さない（docs/logging-and-errors.md）。
// 形の合わない行は捨てる。
export async function fetchDropMarkers(
  signal: AbortSignal,
): Promise<DropMarker[] | null> {
  try {
    const { data, error } = await createClient()
      .from("drop_markers")
      .select("drop_id, lat, lng, expires_at")
      .abortSignal(signal);
    if (error || !Array.isArray(data)) return null;
    return data.flatMap((row) => {
      const marker = parseMarkerRow(row);
      return marker ? [marker] : [];
    });
  } catch {
    return null;
  }
}
