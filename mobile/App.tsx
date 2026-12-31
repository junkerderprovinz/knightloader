import { useCallback, useEffect, useRef, useState } from 'react';
import { ActivityIndicator, BackHandler, Image, StyleSheet, View } from 'react-native';
import { StatusBar } from 'expo-status-bar';
import { SafeAreaProvider, useSafeAreaInsets } from 'react-native-safe-area-context';
import { useFonts } from 'expo-font';
import { CommonActions, NavigationContainer, StackActions, useNavigationContainerRef } from '@react-navigation/native';
import { createNativeStackNavigator } from '@react-navigation/native-stack';
import { useShareIntent } from 'expo-share-intent';
import {
  dismissConnection,
  dropAddressConnections,
  offerPeerAuthOnce,
  listConnections,
  loadActiveConnection,
  loadDefaultConnection,
  setActiveConnectionId,
  makeDefault,
} from './src/storage/connections';
import { loadDeviceName } from './src/api/deviceName';
import type { Instance, ServerConnection } from './src/api/types';
import ConnectionsScreen from './src/screens/ConnectionsScreen';
import RelayConnectScreen from './src/screens/RelayConnectScreen';
import DownloadsScreen from './src/screens/DownloadsScreen';
import AddDownloadScreen from './src/screens/AddDownloadScreen';
import CaptchasScreen from './src/screens/CaptchasScreen';
import SettingsScreen from './src/screens/SettingsScreen';
import LanguagePickerScreen from './src/screens/LanguagePickerScreen';
import ShareScreen from './src/screens/ShareScreen';
import SubscriptionsScreen from './src/screens/SubscriptionsScreen';
import { CaptchaWatch, useCaptchas } from './src/components/CaptchaWatch';
import { NavBar, ToastProvider } from './src/components/shell';
import { fetchAppearance, onRemovedFromGroup, setRainbowPalette } from './src/api/client';
import { ConfirmDialog } from './src/components/ConfirmDialog';
import { Gear, Scan } from './src/components/IconBadge';
import { AppearanceProvider, useAppearance } from './src/theme/AppearanceContext';
import { MotionProvider } from './src/theme/MotionContext';
import { I18nProvider, useT } from './src/i18n/I18nContext';
import { HouseFontReady } from './src/components/Text';
import { HOUSE_FONTS, familyFor } from './src/theme/font';
import { onBatteryAsk, useOpenRequests, useWatch } from './src/watch/watch';
import { takeCnl } from './src/cnl/listener';
import { useCnl } from './src/cnl/useCnl';
import { KnightNavigationBar } from './modules/navigation-bar';
import { KnightWatch, type OpenRequest } from './modules/watch';
import { instanceStack, onScreen, tabOf, tabStep, type ListTab, type SettingsPage, type Tab } from './src/routes';
import { useAppLock } from './src/lock/useAppLock';
import { LockScreen } from './src/lock/LockScreen';

type RootStackParamList = {
  Connections: undefined;
  RelayConnect: undefined;
  Downloads: { peer?: Instance; tab?: ListTab } | undefined;
  AddDownload: { peer?: Instance } | undefined;
  Captchas: undefined;
  Settings: { page?: SettingsPage } | undefined;
  LanguagePicker: undefined;
  Subscriptions: { conn: ServerConnection };
  // `at` tells two shares of the same text apart, so the second one is sent too.
  Share: { text: string; title?: string; passwords?: string[]; page?: string; at: number };
};

const Stack = createNativeStackNavigator<RootStackParamList>();

// The providers sit above everything, because look is applied at the root of
// an app and never by the screen that edits it: a screen that paints itself
// leaves every other screen on the old value.
//
// Motion is its own provider rather than four more fields on the appearance
// one. Appearance is what an instance may lead on, colour, corners and the
// palette, while motion belongs to this phone and the person holding it, never
// travels over the wire, and is half an operating-system setting no server has
// business overriding. It sits outside appearance, because disco's glide is
// motion and reads the level.
export default function App() {
  return (
    <SafeAreaProvider>
      <MotionProvider>
        <AppearanceProvider>
          <I18nProvider>
            <Shell />
          </I18nProvider>
        </AppearanceProvider>
      </MotionProvider>
    </SafeAreaProvider>
  );
}

function Shell() {
  const { c, accent, accentGlyph, dark, light, setInstanceAppearance } = useAppearance();
  // Android draws every app edge to edge, so with three-button navigation the
  // bar covers the foot of each screen unless the screens stop above it.
  const insets = useSafeAreaInsets();
  const [conn, setConn] = useState<ServerConnection | null>(null);
  // The instance marked with the star: the app opens on it and takes its look
  // from it, whichever instance is open at the moment.
  const [standard, setStandard] = useState<ServerConnection | null>(null);
  const refreshStandard = useCallback(() => void loadDefaultConnection().then(setStandard), []);
  const [loading, setLoading] = useState(true);
  // The first screen waits for the house font as it waits for the saved
  // connection, so no label is drawn in the system font and then redrawn.
  const [fontLoaded, fontError] = useFonts(HOUSE_FONTS);
  // The navigator opens on an instance's downloads if one was left active last
  // time, and on the overview otherwise. Opening the connect form on an empty
  // list would put a form in front of somebody who has not seen the app yet,
  // and ConnectionsScreen's empty state offers the same action.
  const [initialState, setInitialState] = useState<ReturnType<typeof instanceStack>>();
  // The captcha banner sits over every screen and opens the list from any of
  // them, and it steps aside while the list is the screen in front.
  const nav = useNavigationContainerRef<RootStackParamList>();
  const [screen, setScreen] = useState<string | undefined>();
  // The tab the screen in front belongs to, which the bar at the foot lights.
  const [tab, setTab] = useState<Tab | null>(null);
  const [listCounts, setListCounts] = useState({ running: 0, collected: 0 });
  const follow = () => {
    const route = nav.getCurrentRoute();
    setScreen(route?.name);
    setTab(tabOf(route?.name, (route?.params as { tab?: ListTab } | undefined)?.tab));
  };
  const goTab = (to: Tab) => {
    const route = nav.getCurrentRoute();
    const from = tabOf(route?.name, (route?.params as { tab?: ListTab } | undefined)?.tab);
    if (!route || from === to || !conn) return;
    if (to === 'Connections') void setActiveConnectionId(null);
    else if (from === 'Connections') void setActiveConnectionId(conn.id);
    const step = tabStep(from, to);
    if (step.kind === 'params') nav.dispatch({ ...CommonActions.setParams(step.params), source: route.key });
    else if (step.kind === 'reset') nav.reset(step.state);
    else if (step.kind === 'popTo') nav.dispatch(StackActions.popTo(step.name, step.params));
    else nav.dispatch(StackActions.push(step.name, step.params));
  };
  const barShown = tab !== null && conn !== null;
  useEffect(() => setListCounts({ running: 0, collected: 0 }), [conn?.id]);
  useEffect(() => KnightNavigationBar?.setLight(!dark), [dark]);
  const { t, lang, worded } = useT();
  const lock = useAppLock(t('lock.title'), t('lock.detail'), c.bg, worded);
  // Set when an instance has taken this phone out of its group.
  const [removed, setRemoved] = useState(false);
  // The names of the connections an older build saved by address, which the
  // first start of this one takes off the list.
  const [addressGone, setAddressGone] = useState<string[]>([]);
  // Set once when a connection lacks the key of the local network, which a
  // new scan of the phrase brings.
  const [peerAuthOffer, setPeerAuthOffer] = useState(false);
  // The scheme only names the key the library clears a share under. Without
  // it the library asks expo-linking for one, which throws in a release build
  // of an app that registers none.
  const { hasShareIntent, shareIntent, resetShareIntent } = useShareIntent({ scheme: 'knightloader' });

  // A share can arrive before the saved connections are read or the navigator
  // exists, so it waits for both.
  useEffect(() => {
    if (!hasShareIntent || loading || screen === undefined) return;
    const text = shareIntent.text ?? shareIntent.webUrl;
    const title = shareIntent.meta?.title;
    resetShareIntent();
    if (text) nav.navigate('Share', { text, title, at: Date.now() });
  }, [hasShareIntent, shareIntent, loading, screen, nav, resetShareIntent]);

  // A tapped notification, held until the saved connection is read and the
  // navigator is up, which on a cold start comes after the tap.
  const [opening, setOpening] = useState<OpenRequest | null>(null);
  const [navReady, setNavReady] = useState(false);
  const connRef = useRef(conn);
  connRef.current = conn;

  useWatch(onScreen(screen, conn?.id ?? null), lock.locked);
  useOpenRequests(setOpening);
  useCnl();
  const [askBattery, setAskBattery] = useState(false);
  useEffect(() => onBatteryAsk(() => setAskBattery(true)), []);

  useEffect(() => {
    if (!opening || loading || !navReady) return;
    setOpening(null);
    if (opening.open === 'cnl') {
      const sent = takeCnl();
      if (sent) {
        nav.navigate('Share', { text: sent.links.join('\n'), title: sent.package, passwords: sent.passwords, page: sent.page, at: Date.now() });
      }
      return;
    }
    void (async () => {
      // The service's own notification names no instance and opens the one
      // that is open already.
      const target = opening.connection
        ? (await listConnections()).find((c) => c.id === opening.connection)
        : connRef.current;
      if (!target) return;
      setConn(target);
      nav.reset(instanceStack(opening.open === 'captcha' ? 'Captchas' : 'Downloads'));
    })();
  }, [opening, loading, navReady, nav]);

  useEffect(() => {
    onRemovedFromGroup(() => {
      setConn(null);
      refreshStandard();
      setRemoved(true);
      if (nav.isReady()) nav.reset({ index: 0, routes: [{ name: 'Connections' }] });
    });
  }, [nav, refreshStandard]);

  useEffect(() => {
    (async () => {
      setAddressGone(await dropAddressConnections());
      setPeerAuthOffer(await offerPeerAuthOnce());
      const [active, standardConn] = await Promise.all([loadActiveConnection(), loadDefaultConnection(), loadDeviceName()]);
      setStandard(standardConn);
      const opening = standardConn ?? active;
      if (opening) {
        setConn(opening);
        setInitialState(instanceStack());
      }
      setLoading(false);
    })();
  }, []);

  // Adopt the look of the default instance. Cleared when there is none, so a
  // default that cannot be reached falls back to the family default rather
  // than keeping the previous instance's colour.
  // Bumped when the default instance answers after it did not, since a phone
  // waiting for approval is refused its look as well.
  const [lookAgain, setLookAgain] = useState(0);
  useEffect(() => {
    let alive = true;
    if (!standard) {
      setInstanceAppearance(undefined);
      return;
    }
    fetchAppearance(standard).then((a) => {
      if (alive) setInstanceAppearance(a);
    });
    return () => {
      alive = false;
    };
  }, [standard, setInstanceAppearance, lookAgain]);

  // Its key keeps the picture going when the screens take over from the spinner.
  const lockScreen = <LockScreen key="lock" lock={lock} />;
  const fontsSettled = fontLoaded || !!fontError;
  if (loading || !fontsSettled) {
    return (
      <HouseFontReady value={fontLoaded}>
        <View style={[styles.loading, { backgroundColor: c.bg }]}>
          <ActivityIndicator color={accentGlyph} size="large" />
        </View>
        {fontsSettled && lockScreen}
      </HouseFontReady>
    );
  }

  return (
    <HouseFontReady value={fontLoaded}>
      <ConfirmDialog
        visible={removed && !lock.locked}
        title={t('group.removedTitle')}
        message={t('group.removedBody')}
        cancelLabel={t('group.removedLater')}
        confirmLabel={t('group.removedRescan')}
        confirmIcon={(ink) => <Scan color={ink} />}
        onCancel={() => setRemoved(false)}
        onConfirm={() => {
          setRemoved(false);
          nav.navigate('RelayConnect');
        }}
      />
      <ConfirmDialog
        visible={addressGone.length > 0 && !lock.locked}
        title={t('connections.addressGoneTitle')}
        message={t('connections.addressGoneBody', { names: addressGone.join(', ') })}
        cancelLabel={t('connections.addressGoneLater')}
        confirmLabel={t('connections.addressGoneScan')}
        confirmIcon={(ink) => <Scan color={ink} />}
        onCancel={() => setAddressGone([])}
        onConfirm={() => {
          setAddressGone([]);
          nav.navigate('RelayConnect');
        }}
      />
      <ConfirmDialog
        visible={peerAuthOffer && addressGone.length === 0 && !lock.locked}
        title={t('connections.peerAuthTitle')}
        message={t('connections.peerAuthBody')}
        cancelLabel={t('connections.peerAuthLater')}
        confirmLabel={t('connections.peerAuthScan')}
        confirmIcon={(ink) => <Scan color={ink} />}
        onCancel={() => setPeerAuthOffer(false)}
        onConfirm={() => {
          setPeerAuthOffer(false);
          nav.navigate('RelayConnect');
        }}
      />
      <ConfirmDialog
        visible={askBattery && !lock.locked}
        title={t('battery.askTitle')}
        message={t('battery.askBody')}
        cancelLabel={t('battery.askLater')}
        confirmLabel={t('battery.askOpen')}
        confirmIcon={(ink) => <Gear color={ink} />}
        onCancel={() => setAskBattery(false)}
        onConfirm={() => {
          setAskBattery(false);
          KnightWatch?.openBatterySettings();
        }}
      />
      <CaptchaWatch
        conn={conn}
        bannerHidden={screen === 'Captchas'}
        onOpen={() => nav.navigate('Captchas')}
      >
        <NavigationContainer
          ref={nav}
          initialState={initialState}
          onReady={() => {
            follow();
            setNavReady(true);
          }}
          onStateChange={follow}
          theme={{
            dark,
            // Built from the resolved tokens rather than a second fixed set: the
            // navigator paints the gaps between screens, and a hard-coded dark
            // there gives a light theme black bars.
            colors: {
              primary: accent,
              background: c.bg,
              card: c.surface,
              text: c.text,
              border: c.border,
              notification: accent,
            },
            fonts: navFonts(lang),
          }}
        >
          <StatusBar style={dark ? 'light' : 'dark'} />
          <View style={{ flex: 1, paddingBottom: insets.bottom, backgroundColor: c.bg }}>
            <ToastProvider bottom={barShown ? TAB_BAR_H : 0} besideFab={barShown}>
              <Stack.Navigator initialRouteName="Connections" screenOptions={{ headerShown: false }}>
                <Stack.Screen name="Connections">
                  {({ navigation }) => (
                    <ConnectionsScreen
                      onActivate={(c) => {
                        setConn(c);
                        navigation.navigate('Downloads', {});
                      }}
                      onAddPress={() => navigation.navigate('RelayConnect')}
                      onOpenSettings={() => navigation.navigate('Settings')}
                      onRestored={() => {
                        setConn(null);
                        refreshStandard();
                      }}
                    />
                  )}
                </Stack.Screen>

                {/* The phrase screen is the one way in, as it is in the browser
                    extension. The name-and-address form it replaced also carried the
                    remote-access QR, which is a bare address, and hand-typed token
                    entry; a connection saved through it keeps working, but there is
                    no way to create another one. */}
                <Stack.Screen name="RelayConnect" options={{ presentation: 'modal' }}>
                  {({ navigation }) => (
                    <RelayConnectScreen
                      onConnected={(c) => {
                        setConn(c);
                        refreshStandard();
                        // In place of this screen, which still shows the words.
                        navigation.reset(instanceStack());
                      }}
                      // goBack rather than navigate('Connections'): this screen is
                      // reached from the overview and from its empty state, and back
                      // means whichever of those it was.
                      onBack={() => navigation.goBack()}
                    />
                  )}
                </Stack.Screen>

                <Stack.Screen name="Downloads">
                  {({ navigation, route }) =>
                    conn ? (
                      <DownloadsScreen
                        conn={conn}
                        peer={route.params?.peer}
                        tab={route.params?.tab}
                        onTab={(next) => navigation.setParams({ tab: next })}
                        onCounts={setListCounts}
                        onAddPress={() => navigation.navigate('AddDownload', { peer: route.params?.peer })}
                        onOpenSettings={() => navigation.navigate('Settings')}
                        onOpenCaptchas={() => navigation.navigate('Captchas')}
                        isDefault={standard?.id === conn.id}
                        onReached={() => {
                          if (!route.params?.peer && standard?.id === conn.id) setLookAgain((n) => n + 1);
                        }}
                        onMakeDefault={
                          route.params?.peer
                            ? undefined
                            : async () => {
                                await makeDefault(conn);
                                setStandard(conn);
                              }
                        }
                          onBackToOwn={route.params?.peer ? () => navigation.goBack() : undefined}
                        // Removing the connection this screen is about leaves it as
                        // well, back to the overview, where the list of what is left
                        // lives.
                        onRemoveConnection={
                          route.params?.peer
                            ? undefined
                            : async () => {
                                await dismissConnection(conn.id);
                                await setActiveConnectionId(null);
                                setConn(null);
                                refreshStandard();
                                navigation.reset({ index: 0, routes: [{ name: 'Connections' }] });
                              }
                        }
                      />
                    ) : null
                  }
                </Stack.Screen>

                {/* There is no Instances screen: the overview is the list of
                    instances, since every member of the group is a connection there.
                    DownloadsScreen and AddDownloadScreen keep their `peer` branch,
                    the proxy path (/api/instances/{name}) a peer view would need,
                    although nothing sets it today. */}

                <Stack.Screen name="AddDownload" options={{ presentation: 'modal' }}>
                  {({ navigation, route }) =>
                    conn ? (
                      <AddDownloadScreen conn={conn} peer={route.params?.peer} onDone={() => navigation.goBack()} />
                    ) : null
                  }
                </Stack.Screen>

                <Stack.Screen name="Share" options={{ presentation: 'modal' }}>
                  {({ navigation, route }) => (
                    <ShareScreen
                      key={route.params.at}
                      text={route.params.text}
                      title={route.params.title}
                      passwords={route.params.passwords}
                      page={route.params.page}
                      defaultId={standard?.id}
                      onOpen={async (c) => {
                        await setActiveConnectionId(c.id);
                        setConn(c);
                        // A fresh Downloads screen, so it opens on the collector
                        // whichever instance was on screen before.
                        navigation.reset(instanceStack('Downloads', 'collector'));
                      }}
                      onConnect={() => navigation.navigate('RelayConnect')}
                      // Back to the app the share came from.
                      onClose={() => BackHandler.exitApp()}
                    />
                  )}
                </Stack.Screen>

                <Stack.Screen name="Captchas">
                  {({ navigation }) => (conn ? <CaptchasScreen conn={conn} onOpenSettings={() => navigation.navigate('Settings')} /> : null)}
                </Stack.Screen>

                <Stack.Screen name="Settings">
                  {({ navigation, route }) => (
                    <SettingsScreen
                      page={route.params?.page}
                      onOpenPage={(page) => navigation.push('Settings', { page })}
                      onBack={() => navigation.goBack()}
                      onOpenLanguagePicker={() => navigation.navigate('LanguagePicker')}
                      onOpenSubscriptions={(c) => navigation.navigate('Subscriptions', { conn: c })}
                      onRestored={() => {
                        setConn(null);
                        refreshStandard();
                      }}
                      onRemovedAllConnections={() => {
                        setConn(null);
                        setStandard(null);
                        navigation.reset({ index: 0, routes: [{ name: 'Connections' }] });
                      }}
                      onRefreshAppearance={() => {
                        // "Follow the instance" has just cleared the local
                        // overrides, so the instance is asked again rather than the
                        // screen falling back to the look fetched at startup.
                        if (standard) void fetchAppearance(standard).then(setInstanceAppearance);
                      }}
                      // The rainbow palette belongs to the instance, so editing one
                      // is a write over the wire rather than a local preference (see
                      // setRainbowPalette. Passed only when there is a connection,
                      // which is what makes the settings screen drop the row and say
                      // why instead of drawing eight swatches no press can reach.
                      onSetPalette={
                        standard
                          ? async (palette) => setInstanceAppearance(await setRainbowPalette(standard, palette))
                          : undefined
                      }
                    />
                  )}
                </Stack.Screen>

                <Stack.Screen name="LanguagePicker">
                  {({ navigation }) => <LanguagePickerScreen onBack={() => navigation.goBack()} />}
                </Stack.Screen>

                {/* Opened from the settings for one saved instance, whichever is
                    active, since the subscriptions belong to that instance. */}
                <Stack.Screen name="Subscriptions">
                  {({ navigation, route }) => (
                    <SubscriptionsScreen conn={route.params.conn} onBack={() => navigation.goBack()} />
                  )}
                </Stack.Screen>
              </Stack.Navigator>
              {barShown && <TabBar current={tab} counts={listCounts} onGo={goTab} />}
            </ToastProvider>
          </View>
        </NavigationContainer>
      </CaptchaWatch>
      {/* Android draws the app under the status bar, so the page's ground
          stands behind the clock and a scrolled page passes under it instead
          of running through it. */}
      <View pointerEvents="none" style={[styles.statusGround, { height: insets.top, backgroundColor: c.bg }]} />
      {/* The stone, the light's hidden level: a fine grain over every screen,
          out of the finger's way. Each speck lightens or darkens what is under
          it, so the page keeps its colours. */}
      {light === 'stone' && (
        <Image source={GRAIN} resizeMode="repeat" pointerEvents="none" style={styles.grain} />
      )}
      {lockScreen}
    </HouseFontReady>
  );
}

/** The tab bar's height with the room under it. */
const TAB_BAR_H = 66;

/** The four tabs: the overview of the group, and the open instance's
 *  downloads, collector and captchas, each with what waits there. */
function TabBar({
  current,
  counts,
  onGo,
}: {
  current: Tab | null;
  counts: { running: number; collected: number };
  onGo: (tab: Tab) => void;
}) {
  const { t } = useT();
  const { list: captchas } = useCaptchas();
  return (
    <NavBar<Tab>
      current={current}
      onGo={onGo}
      tabs={[
        { key: 'Connections', label: t('downloads.overviewLink'), glyph: 'dashboard' },
        { key: 'Downloads', label: t('downloads.tabDownloads'), glyph: 'downloadArrow', count: counts.running },
        { key: 'Collector', label: t('downloads.tabCollector'), glyph: 'collector', count: counts.collected },
        { key: 'Captchas', label: t('captcha.screenTitle'), glyph: 'captcha', count: captchas.length },
      ]}
    />
  );
}

// The navigator draws its own text, outside components/Text.tsx, so each entry
// names its house font cut itself. The weight is left at normal because the cut
// already carries it, and on Android a bold weight on top of a runtime-loaded
// family falls back to the system font.
const navFonts = (lang: string) => ({
  regular: { fontFamily: familyFor(400, lang), fontWeight: 'normal' as const },
  medium: { fontFamily: familyFor(500, lang), fontWeight: 'normal' as const },
  bold: { fontFamily: familyFor(600, lang), fontWeight: 'normal' as const },
  heavy: { fontFamily: familyFor(600, lang), fontWeight: 'normal' as const },
});

const GRAIN = require('./assets/grain.png');

const styles = StyleSheet.create({
  // The ground colour is applied inline from the resolved tokens rather than
  // baked in here: a stylesheet is built once and cannot follow a theme change.
  loading: { flex: 1, alignItems: 'center', justifyContent: 'center' },
  statusGround: { position: 'absolute', top: 0, left: 0, right: 0 },
  grain: { position: 'absolute', top: 0, left: 0, width: '100%', height: '100%', opacity: 0.1, mixBlendMode: 'overlay' },
});
