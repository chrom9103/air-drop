import { createClient } from "@/lib/supabase/client";
import { type CampusBoundary, parseCampusBoundary } from "./campus";

// campus の境界を supabase-js で読む（docs/pages/map.md）。読めるのはログイン済みの利用者だけ（RLS）。
// boundary は geography 型で、そのまま読むと 16 進の EWKB の文字列で返る。
// geometry に変えると Postgres が GeoJSON で返すので、select の中で型を変える。
// 失敗しても投げずに null を返す（地図は境界なしで出す）。エラーの詳細は console に出さない（docs/logging-and-errors.md）。
const CAMPUS_ID = 1;

export async function fetchCampusBoundary(
  signal: AbortSignal,
): Promise<CampusBoundary | null> {
  try {
    const { data, error } = await createClient()
      .from("campus")
      .select("boundary:boundary::geometry")
      .eq("id", CAMPUS_ID)
      .abortSignal(signal)
      .maybeSingle();
    if (error || !data) return null;
    return parseCampusBoundary((data as { boundary?: unknown }).boundary);
  } catch {
    return null;
  }
}
