import type { Metadata } from "next";
import { Suspense } from "react";
import { AdminScreen } from "@/components/admin/admin-screen";

export const metadata: Metadata = {
  title: "通報 - AirDrop 管理",
  robots: { index: false, follow: false },
};

// 管理画面（F1、docs/pages/admin/index.md）。運営でなければ、proxy（lib/supabase/session.ts）が
// この画面に入る前にアプリの地図（/）へ戻す。中身はブラウザから Go の API を直接読む。
export default function AdminPage() {
  return (
    <Suspense>
      <AdminScreen />
    </Suspense>
  );
}
