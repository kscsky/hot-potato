import React, { useCallback, useEffect, useMemo, useState } from "react";
import {
  ActivityIndicator,
  Alert,
  FlatList,
  KeyboardAvoidingView,
  Platform,
  Pressable,
  RefreshControl,
  SafeAreaView,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  View,
} from "react-native";
import { StatusBar } from "expo-status-bar";
import Constants from "expo-constants";
import * as Device from "expo-device";
import * as Notifications from "expo-notifications";
import * as SecureStore from "expo-secure-store";
import { ApiClient, ApiError } from "./api";
import { issueTargetFromURL } from "./links";
import type {
  Comment, DeviceSession, InboxItem, IssueDetail, Me,
} from "./types";

Notifications.setNotificationHandler({
  handleNotification: async () => ({
    shouldShowBanner: true,
    shouldShowList: true,
    shouldPlaySound: true,
    shouldSetBadge: false,
  }),
});

const BASE_URL_KEY = "hotpotato.api.base-url";
const DEFAULT_BASE_URL =
  process.env.EXPO_PUBLIC_API_URL ?? "http://localhost:18080";

type Session = {
  api: ApiClient;
  me: Me;
  workspaceSlug: string;
  workspaceId: string;
  workspaceName: string;
};

type Screen =
  | { name: "inbox" }
  | { name: "issue"; slug: string; issueId: string }
  | { name: "settings" };

export default function App() {
  const [session, setSession] = useState<Session | null>(null);
  const [screen, setScreen] = useState<Screen>({ name: "inbox" });

  useEffect(() => {
    if (!session) return;
    const subscription = Notifications.addNotificationResponseReceivedListener((response) => {
      const data = response.notification.request.content.data as Record<string, unknown>;
      const target = issueTargetFromURL(data?.url);
      if (target) setScreen({ name: "issue", slug: target.slug, issueId: target.issueId });
    });
    return () => subscription.remove();
  }, [session]);

  if (!session) {
    return <LoginScreen onLogin={setSession} />;
  }
  return (
    <SafeAreaView style={styles.safe}>
      <StatusBar style="dark" />
      <View style={styles.appHeader}>
        <View>
          <Text style={styles.brand}>Hot Potato</Text>
          <Text style={styles.workspace}>{session.workspaceName}</Text>
        </View>
        <Pressable
          onPress={() =>
            setScreen(screen.name === "settings" ? { name: "inbox" } : { name: "settings" })
          }
          style={styles.headerButton}
        >
          <Text style={styles.headerButtonText}>
            {screen.name === "settings" ? "返回" : "设置"}
          </Text>
        </Pressable>
      </View>
      {screen.name === "inbox" ? (
        <InboxScreen
          session={session}
          onOpen={(item) =>
            setScreen({ name: "issue", slug: session.workspaceSlug, issueId: item.issue_id })
          }
        />
      ) : screen.name === "issue" ? (
        <IssueScreen
          session={session}
          issueId={screen.issueId}
          onBack={() => setScreen({ name: "inbox" })}
          onOpenIssue={(issueId) =>
            setScreen({ name: "issue", slug: session.workspaceSlug, issueId })
          }
        />
      ) : (
        <SettingsScreen session={session} onLogout={() => setSession(null)} />
      )}
    </SafeAreaView>
  );
}

function LoginScreen({ onLogin }: { onLogin: (session: Session) => void }) {
  const [baseUrl, setBaseUrl] = useState(DEFAULT_BASE_URL);
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    SecureStore.getItemAsync(BASE_URL_KEY)
      .then((value) => {
        if (value) setBaseUrl(value);
      })
      .catch(() => {});
  }, []);

  async function submit() {
    setBusy(true);
    setError(null);
    try {
      const api = new ApiClient(baseUrl);
      const me = await api.login(email.trim(), password);
      const membership = me.memberships[0];
      if (!membership) {
        setError("账号还没有加入工作区，请先在 Web 端创建工作区。");
        return;
      }
      await SecureStore.setItemAsync(BASE_URL_KEY, api.baseUrl).catch(() => {});
      const session: Session = {
        api,
        me,
        workspaceSlug: membership.workspace_slug,
        workspaceId: membership.workspace_id,
        workspaceName: membership.workspace_name,
      };
      onLogin(session);
      registerPush(api, membership.workspace_id).catch(() => {});
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "登录失败，请检查地址与网络。");
    } finally {
      setBusy(false);
    }
  }

  return (
    <SafeAreaView style={styles.safe}>
      <StatusBar style="dark" />
      <KeyboardAvoidingView
        style={styles.loginWrap}
        behavior={Platform.OS === "ios" ? "padding" : undefined}
      >
        <Text style={styles.eyebrow}>HOT POTATO · MOBILE</Text>
        <Text style={styles.loginTitle}>接住再走，别让它掉。</Text>
        <Text style={styles.loginHint}>
          手机端只做查看、审核、评论和推送；Agent 运行仍在桌面 runtime 上。
        </Text>
        <View style={styles.card}>
          <Field label="服务器地址" value={baseUrl} onChangeText={setBaseUrl} autoCapitalize="none" />
          <Field
            label="邮箱"
            value={email}
            onChangeText={setEmail}
            autoCapitalize="none"
            keyboardType="email-address"
          />
          <Field label="密码" value={password} onChangeText={setPassword} secureTextEntry />
          {error ? <Text style={styles.error}>{error}</Text> : null}
          <Pressable
            onPress={submit}
            disabled={busy || !email.trim() || !password}
            style={[styles.primaryButton, (busy || !email.trim() || !password) && styles.disabled]}
          >
            {busy ? <ActivityIndicator color="#fff" /> : <Text style={styles.primaryText}>登录</Text>}
          </Pressable>
        </View>
      </KeyboardAvoidingView>
    </SafeAreaView>
  );
}

function Field({
  label,
  value,
  onChangeText,
  secureTextEntry,
  autoCapitalize,
  keyboardType,
}: {
  label: string;
  value: string;
  onChangeText: (value: string) => void;
  secureTextEntry?: boolean;
  autoCapitalize?: "none" | "sentences";
  keyboardType?: "default" | "email-address";
}) {
  return (
    <View style={styles.field}>
      <Text style={styles.fieldLabel}>{label}</Text>
      <TextInput
        value={value}
        onChangeText={onChangeText}
        secureTextEntry={secureTextEntry}
        autoCapitalize={autoCapitalize}
        keyboardType={keyboardType}
        autoCorrect={false}
        style={styles.input}
      />
    </View>
  );
}

function InboxScreen({
  session,
  onOpen,
}: {
  session: Session;
  onOpen: (item: InboxItem) => void;
}) {
  const [items, setItems] = useState<InboxItem[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [refreshing, setRefreshing] = useState(false);
  const [loading, setLoading] = useState(true);

  const load = useCallback(async () => {
    try {
      const result = await session.api.inbox(session.workspaceSlug);
      setItems(result.items);
      setError(null);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "加载失败。");
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  }, [session]);

  useEffect(() => {
    void load();
  }, [load]);

  return (
    <FlatList
      contentContainerStyle={styles.list}
      data={items}
      keyExtractor={(item) => `${item.kind}-${item.turn_id || item.issue_id}`}
      refreshControl={
        <RefreshControl
          refreshing={refreshing}
          onRefresh={() => {
            setRefreshing(true);
            void load();
          }}
        />
      }
      ListHeaderComponent={
        <View style={styles.listHeader}>
          <Text style={styles.sectionTitle}>Inbox</Text>
          <Text style={styles.muted}>待审核、轮到你、失败和离线都汇总在这里。</Text>
          {error ? <Text style={styles.error}>{error}</Text> : null}
        </View>
      }
      ListEmptyComponent={
        loading ? (
          <ActivityIndicator color="#e46d45" style={{ marginTop: 32 }} />
        ) : (
          <Text style={styles.empty}>现在没有需要处理的回合。</Text>
        )
      }
      renderItem={({ item }) => (
        <Pressable style={styles.rowCard} onPress={() => onOpen(item)}>
          <View style={styles.rowTop}>
            <Text style={styles.rowTitle} numberOfLines={1}>
              {item.issue_title}
            </Text>
            <View style={[styles.badge, badgeStyle(item.state)]}>
              <Text style={styles.badgeText}>{stateLabel(item.state)}</Text>
            </View>
          </View>
          <Text style={styles.muted} numberOfLines={1}>
            第 {item.position} 棒 · {item.turn_title || item.issue_title}
          </Text>
          <Text style={styles.small}>承接：{item.holder_label || "未绑定"}</Text>
        </Pressable>
      )}
    />
  );
}

function IssueScreen({
  session,
  issueId,
  onBack,
  onOpenIssue,
}: {
  session: Session;
  issueId: string;
  onBack: () => void;
  onOpenIssue: (issueId: string) => void;
}) {
  const [detail, setDetail] = useState<IssueDetail | null>(null);
  const [comments, setComments] = useState<Comment[]>([]);
  const [message, setMessage] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    try {
      const [nextDetail, nextComments] = await Promise.all([
        session.api.issue(session.workspaceSlug, issueId),
        session.api.comments(session.workspaceSlug, issueId),
      ]);
      setDetail(nextDetail);
      setComments([...nextComments.comments].reverse());
      setError(null);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "加载失败。");
    }
  }, [session, issueId]);

  useEffect(() => {
    void load();
  }, [load]);

  const current = useMemo(() => {
    if (!detail) return null;
    return (
      detail.turns.find((turn) => turn.id === detail.current_turn_id) ??
      [...detail.turns].reverse().find((turn) => turn.state !== "pending" && turn.state !== "done") ??
      null
    );
  }, [detail]);

  async function approve() {
    if (!current) return;
    setBusy(true);
    setError(null);
    try {
      await session.api.approve(session.workspaceSlug, issueId, current.id);
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "审核失败。");
    } finally {
      setBusy(false);
    }
  }

  async function sendComment() {
    const body = message.trim();
    if (!body) return;
    setBusy(true);
    setError(null);
    try {
      await session.api.comment(session.workspaceSlug, issueId, body);
      setMessage("");
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "发送失败。");
    } finally {
      setBusy(false);
    }
  }

  if (!detail) {
    return (
      <View style={styles.center}>
        {error ? <Text style={styles.error}>{error}</Text> : <ActivityIndicator color="#e46d45" />}
        <Pressable onPress={onBack} style={styles.linkButton}>
          <Text style={styles.linkText}>返回 Inbox</Text>
        </Pressable>
      </View>
    );
  }

  return (
    <ScrollView contentContainerStyle={styles.list}>
      <Pressable onPress={onBack}>
        <Text style={styles.linkText}>← Inbox</Text>
      </Pressable>
      <Text style={styles.title}>{detail.issue.title}</Text>
      <Text style={styles.muted}>
        {detail.issue.status === "done" ? "已完成" : "进行中"} · {detail.turns.length} 棒
      </Text>
      {detail.issue.description ? (
        <Text style={styles.bodyText}>{detail.issue.description}</Text>
      ) : null}
      {current ? (
        <View style={styles.turnCard}>
          <Text style={styles.sectionTitle}>
            第 {current.position} 棒 · {current.title}
          </Text>
          <Text style={styles.muted}>
            {stateLabel(current.state)} · {current.holder_label}
          </Text>
          {current.handoff ? (
            <View style={styles.handoff}>
              <Text style={styles.handoffTitle}>交接摘要</Text>
              <Text style={styles.bodyText}>{current.handoff.summary}</Text>
              {current.handoff.next_brief ? (
                <Text style={styles.small}>下一棒：{current.handoff.next_brief}</Text>
              ) : null}
            </View>
          ) : null}
          {current.state === "review" ? (
            <Pressable
              onPress={approve}
              disabled={busy}
              style={[styles.primaryButton, busy && styles.disabled]}
            >
              <Text style={styles.primaryText}>{busy ? "正在批准…" : "批准交接"}</Text>
            </Pressable>
          ) : null}
        </View>
      ) : null}
      {error ? <Text style={styles.error}>{error}</Text> : null}
      <Text style={styles.sectionTitle}>讨论</Text>
      {comments.length === 0 ? <Text style={styles.empty}>还没有评论。</Text> : null}
      {comments.map((comment) => (
        <View key={comment.id} style={styles.comment}>
          <Text style={styles.commentHead}>
            {comment.author_label || comment.author_kind} ·{" "}
            {new Date(comment.created_at).toLocaleString()}
          </Text>
          <Text style={styles.bodyText}>{comment.body}</Text>
        </View>
      ))}
      <View style={styles.composer}>
        <TextInput
          value={message}
          onChangeText={setMessage}
          placeholder="留下上下文或审核意见…"
          multiline
          style={[styles.input, styles.multiline]}
        />
        <Pressable
          onPress={sendComment}
          disabled={busy || !message.trim()}
          style={[styles.primaryButton, (busy || !message.trim()) && styles.disabled]}
        >
          <Text style={styles.primaryText}>发表评论</Text>
        </Pressable>
      </View>
      {detail.turns.length > 0 ? (
        <Pressable
          onPress={() => onOpenIssue(detail.issue.id)}
          style={styles.linkButton}
        >
          <Text style={styles.linkText}>刷新当前任务</Text>
        </Pressable>
      ) : null}
    </ScrollView>
  );
}

function SettingsScreen({
  session,
  onLogout,
}: {
  session: Session;
  onLogout: () => void;
}) {
  const [devices, setDevices] = useState<DeviceSession[]>([]);
  const [pushState, setPushState] = useState("未注册");
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    try {
      const result = await session.api.devices();
      setDevices(result.devices);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "设备加载失败。");
    }
  }, [session]);

  useEffect(() => {
    void load();
  }, [load]);

  async function enablePush() {
    try {
      await registerPush(session.api, session.workspaceId);
      setPushState("已注册");
    } catch (err) {
      setPushState(err instanceof Error ? err.message : "注册失败");
    }
  }

  async function revoke(device: DeviceSession) {
    Alert.alert("撤销设备", `撤销 ${device.device_name}？该设备的登录和推送会立即失效。`, [
      { text: "取消", style: "cancel" },
      {
        text: "撤销",
        style: "destructive",
        onPress: async () => {
          try {
            await session.api.revokeDevice(device.id);
            await load();
          } catch (err) {
            setError(err instanceof ApiError ? err.message : "撤销失败。");
          }
        },
      },
    ]);
  }

  return (
    <ScrollView contentContainerStyle={styles.list}>
      <Text style={styles.sectionTitle}>本机推送</Text>
      <Text style={styles.muted}>推送只带任务标题和深链，不包含交接正文。</Text>
      <Pressable onPress={enablePush} style={styles.primaryButton}>
        <Text style={styles.primaryText}>注册 Expo Push · {pushState}</Text>
      </Pressable>
      <Text style={[styles.sectionTitle, { marginTop: 26 }]}>设备</Text>
      {error ? <Text style={styles.error}>{error}</Text> : null}
      {devices.map((device) => (
        <View key={device.id} style={styles.rowCard}>
          <Text style={styles.rowTitle}>
            {device.device_name}
            {device.current ? " · 当前设备" : ""}
          </Text>
          <Text style={styles.small}>
            {device.platform} · 最后活跃 {new Date(device.last_seen_at).toLocaleString()}
          </Text>
          {!device.current ? (
            <Pressable onPress={() => revoke(device)}>
              <Text style={styles.dangerText}>撤销</Text>
            </Pressable>
          ) : null}
        </View>
      ))}
      <Pressable
        onPress={async () => {
          await session.api.logout();
          onLogout();
        }}
        style={[styles.ghostButton, { marginTop: 28 }]}
      >
        <Text style={styles.ghostText}>退出登录</Text>
      </Pressable>
    </ScrollView>
  );
}

async function registerPush(api: ApiClient, workspaceId: string) {
  if (!Device.isDevice) {
    throw new Error("模拟器不支持推送，请在真机运行。");
  }
  if (Platform.OS === "android") {
    await Notifications.setNotificationChannelAsync("default", {
      name: "default",
      importance: Notifications.AndroidImportance.MAX,
    });
  }
  const existing = await Notifications.getPermissionsAsync();
  let status = existing.status;
  if (status !== "granted") {
    status = (await Notifications.requestPermissionsAsync()).status;
  }
  if (status !== "granted") {
    throw new Error("请先在系统设置中允许通知。");
  }
  const projectId =
    (Constants.expoConfig?.extra as { eas?: { projectId?: string } } | undefined)?.eas?.projectId ??
    process.env.EXPO_PUBLIC_EAS_PROJECT_ID;
  if (!projectId || projectId.startsWith("00000000")) {
    throw new Error("尚未配置 EAS projectId。");
  }
  const token = await Notifications.getExpoPushTokenAsync({ projectId });
  await api.registerPushToken({
    token: token.data,
    platform: Platform.OS,
    workspaceId,
  });
}

function stateLabel(state: string): string {
  switch (state) {
    case "review":
      return "待审核";
    case "ready":
      return "轮到你";
    case "running":
      return "执行中";
    case "waiting":
      return "已停住";
    case "done":
      return "已完成";
    case "skipped":
      return "已跳过";
    default:
      return state;
  }
}

function badgeStyle(state: string) {
  if (state === "waiting") return styles.badgeWarn;
  if (state === "done" || state === "review") return styles.badgeOk;
  return styles.badgeInfo;
}

const styles = StyleSheet.create({
  safe: { flex: 1, backgroundColor: "#faf7f2" },
  appHeader: {
    paddingHorizontal: 20,
    paddingVertical: 14,
    flexDirection: "row",
    justifyContent: "space-between",
    alignItems: "center",
    borderBottomWidth: 1,
    borderBottomColor: "#e6ded2",
    backgroundColor: "#fffdf9",
  },
  brand: { fontSize: 20, fontWeight: "700", color: "#1d2b30" },
  workspace: { color: "#6f7d82", fontSize: 12, marginTop: 2 },
  headerButton: {
    borderWidth: 1,
    borderColor: "#d9cfc2",
    borderRadius: 9,
    paddingHorizontal: 12,
    paddingVertical: 7,
  },
  headerButtonText: { color: "#3e4d53", fontWeight: "600" },
  loginWrap: { flex: 1, justifyContent: "center", padding: 24 },
  eyebrow: { color: "#e46d45", fontSize: 11, letterSpacing: 2, fontWeight: "700" },
  loginTitle: {
    fontSize: 38,
    lineHeight: 42,
    letterSpacing: -1.4,
    fontWeight: "700",
    color: "#1d2b30",
    marginTop: 10,
  },
  loginHint: { color: "#6f7d82", marginTop: 12, marginBottom: 22, lineHeight: 21 },
  card: {
    backgroundColor: "#fffdf9",
    borderWidth: 1,
    borderColor: "#e6ded2",
    borderRadius: 18,
    padding: 18,
  },
  field: { marginBottom: 12 },
  fieldLabel: { color: "#4a5a60", fontSize: 12, fontWeight: "600", marginBottom: 6 },
  input: {
    borderWidth: 1,
    borderColor: "#d9cfc2",
    borderRadius: 10,
    paddingHorizontal: 12,
    paddingVertical: Platform.OS === "ios" ? 12 : 9,
    color: "#1d2b30",
    backgroundColor: "#fff",
    fontSize: 15,
  },
  multiline: { minHeight: 80, textAlignVertical: "top" },
  primaryButton: {
    backgroundColor: "#e46d45",
    borderRadius: 10,
    paddingVertical: 12,
    alignItems: "center",
    marginTop: 10,
  },
  primaryText: { color: "#fff", fontWeight: "700", fontSize: 15 },
  disabled: { opacity: 0.45 },
  ghostButton: {
    borderWidth: 1,
    borderColor: "#d9cfc2",
    borderRadius: 10,
    paddingVertical: 12,
    alignItems: "center",
  },
  ghostText: { color: "#3e4d53", fontWeight: "600" },
  list: { padding: 20, paddingBottom: 48 },
  listHeader: { marginBottom: 14 },
  sectionTitle: { fontSize: 20, fontWeight: "700", color: "#1d2b30", marginBottom: 6 },
  title: { fontSize: 30, fontWeight: "700", color: "#1d2b30", marginTop: 10, lineHeight: 35 },
  muted: { color: "#6f7d82", fontSize: 13, lineHeight: 20 },
  small: { color: "#87949a", fontSize: 12, marginTop: 4 },
  empty: { color: "#87949a", textAlign: "center", marginTop: 24 },
  error: { color: "#b0443b", marginTop: 10, marginBottom: 6 },
  rowCard: {
    backgroundColor: "#fffdf9",
    borderWidth: 1,
    borderColor: "#e6ded2",
    borderRadius: 14,
    padding: 14,
    marginBottom: 10,
  },
  rowTop: { flexDirection: "row", alignItems: "center", gap: 8 },
  rowTitle: { flex: 1, fontSize: 15, fontWeight: "700", color: "#1d2b30" },
  badge: { borderRadius: 999, paddingHorizontal: 9, paddingVertical: 3 },
  badgeInfo: { backgroundColor: "#e8f0f1" },
  badgeOk: { backgroundColor: "#e3f2ea" },
  badgeWarn: { backgroundColor: "#fbf0d9" },
  badgeText: { fontSize: 11, fontWeight: "700", color: "#37555c" },
  bodyText: { color: "#34464c", fontSize: 15, lineHeight: 23, marginTop: 8 },
  turnCard: {
    backgroundColor: "#fffdf9",
    borderWidth: 1,
    borderColor: "#e6ded2",
    borderRadius: 16,
    padding: 16,
    marginTop: 18,
  },
  handoff: { backgroundColor: "#f4efe7", borderRadius: 12, padding: 12, marginTop: 12 },
  handoffTitle: { fontWeight: "700", color: "#3a4a50", marginBottom: 2 },
  comment: {
    backgroundColor: "#fffdf9",
    borderLeftWidth: 3,
    borderLeftColor: "#e0d6c8",
    borderRadius: 10,
    padding: 12,
    marginTop: 10,
  },
  commentHead: { color: "#87949a", fontSize: 11, fontWeight: "600" },
  composer: { marginTop: 18 },
  center: { flex: 1, alignItems: "center", justifyContent: "center", padding: 24 },
  linkButton: { marginTop: 16, alignItems: "center" },
  linkText: { color: "#c65a35", fontWeight: "600" },
  dangerText: { color: "#b0443b", fontWeight: "600", marginTop: 8 },
});
