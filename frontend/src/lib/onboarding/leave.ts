// API が 401 unauthorized を返したときに、ログイン画面（A2）へ戻す関数を作る。
// show（ログイン画面を出す）はすぐに呼び、signOut（この端末のセッションを消す）は終わるのを待たない。
// signOut は Supabase の Auth サーバーと通信し、その通信には期限がないため（lib/supabase/auth.ts）。
// 待つと、Auth サーバーが遅いときに、真っ白な画面や押せないボタンのまま止まる。
// 何度呼ばれても、消すのとログイン画面を出すのは1回だけにする（読み込みと送信の両方から 401 が届くことがある）。
export function createLeaveToLogin(
  show: () => void,
  signOut: () => Promise<void>,
): () => void {
  let left = false;
  return () => {
    if (left) return;
    left = true;
    void signOut();
    show();
  };
}
