import { useEffect, useMemo, useState, type CSSProperties } from 'react';

import { Button, Modal, useTooltip } from './ui';
import { CoinMark } from './donateMarks';
import { QRCode } from './QRCode';
import { hueVars } from '../lib/appearance';
import { qrMatrix } from '../lib/qrmatrix';
import { IconCheckDrawn, IconClose, IconCopy } from '../lib/icons';
import { copyToClipboard } from '../lib/clipboard';
import { CRYPTO_COINS, type CryptoCoin, type CryptoNetwork } from '../lib/donate';
import { useT } from '../lib/i18n';
import { useLabelMode } from '../lib/labelModes';

/**
 * CryptoDonateDialog shows a QR code and address for the chosen coin and
 * network. Every network offered carries its own address (see lib/donate.ts),
 * so a donor can never send over a chain nobody receives on.
 */
export function CryptoDonateDialog({ onClose }: { onClose: () => void }) {
  const { t } = useT();
  const [coin, setCoin] = useState<CryptoCoin>(CRYPTO_COINS[0]!);
  const [network, setNetwork] = useState<CryptoNetwork>(CRYPTO_COINS[0]!.networks[0]!);
  const [copied, setCopied] = useState(false);
  const matrix = useMemo(() => qrMatrix(network.address), [network.address]);

  // In `hover` mode the ticker shows under the pointer, and the selected coin
  // always keeps its word.
  const labels = useLabelMode('buttons');
  const showMark = labels !== 'text';
  const showTicker = labels !== 'glyph';
  const tickerOnHover = labels === 'hover';

  useEffect(() => {
    if (!copied) return;
    const id = setTimeout(() => setCopied(false), 1500);
    return () => clearTimeout(id);
  }, [copied]);

  // Always the new coin's first network, never a chain carried over unchecked.
  function pickCoin(next: CryptoCoin) {
    setCoin(next);
    setNetwork(next.networks[0]!);
    setCopied(false);
  }

  return (
    <Modal
      title={t('settings.about.cryptoTitle')}
      hint={t('settings.about.cryptoIntro')}
      onClose={onClose}
      footer={
        <Button
          kind="primary"
          labelled
          icon={<IconClose width={16} height={16} />}
          title={t('common.close')}
          onClick={onClose}
        />
      }
    >
      <p className="text-sm text-stone-text">{t('settings.about.donateAppealCrypto')}</p>
      <div className="glim-give-well">
        <QRCode matrix={matrix} label={network.address} size={240} />
        {/* Never shortened: an address is checked by eye before sending. */}
        <p dir="ltr" className="glim-give-address glim-num">
          {network.address}
        </p>
        {/* Shown even for a single network, since it names the address's chain.
            Chain names have no symbol, so they stay words in every label mode.
            The chosen chain wears its coin's colour, since another hue would
            name another coin. */}
        <div className="glim-give-networks" role="listbox" aria-label={t('settings.about.cryptoNetworks')}>
          {coin.networks.map((n) => (
            <button
              key={n.id}
              type="button"
              role="option"
              aria-selected={n.id === network.id}
              onClick={() => {
                setNetwork(n);
                setCopied(false);
              }}
              style={coinColour(coin)}
              className={`glim-give-network glim-hue${n.id === network.id ? ' glim-active glim-give-network--own' : ''}`}
            >
              {n.name}
            </button>
          ))}
        </div>
        {/* Such as "no memo needed", which exchanges train people to look for. */}
        {network.noteKey && <p className="glim-give-note">{t(network.noteKey)}</p>}
        <Button
          icon={copied ? <IconCheckDrawn /> : <IconCopy />}
          kind="primary"
          onClick={() => {
            void copyToClipboard(network.address).then(setCopied);
          }}
        >
          {copied ? t('common.copied') : t('common.copy')}
        </Button>
      </div>

      {/* Tiles, since a coin's mark is recognised faster than its name. */}
      <div className="glim-give-coins" role="listbox" aria-label={t('settings.about.cryptoTitle')}>
        {CRYPTO_COINS.map((c) => (
          <CoinTile
            key={c.id}
            coin={c}
            selected={c.id === coin.id}
            showMark={showMark}
            showTicker={showTicker}
            tickerOnHover={tickerOnHover}
            onPick={() => pickCoin(c)}
          />
        ))}
      </div>
    </Modal>
  );
}

// Collapsed rather than omitted, so the ticker grows back in place without
// re-measuring the tile, as Tabs.tsx hides rail labels. Only its size and
// opacity move, on the label dials: its colour changes with the lit tile, in
// the same frame.
const HIDDEN_TICKER =
  'glim-label-reactive glim-label-reactive-y leading-[1.4] max-h-0 opacity-0 group-hover:max-h-[1.4em] ' +
  'group-hover:opacity-100 group-focus-visible:max-h-[1.4em] group-focus-visible:opacity-100';

/** A coin's rainbow position and its own colour, which its tile and its chosen chain both wear. */
function coinColour(coin: CryptoCoin): CSSProperties {
  return {
    ...hueVars(CRYPTO_COINS.indexOf(coin)),
    '--tile': coin.tile.color,
    '--tile-ink': coin.tile.ink,
  } as CSSProperties;
}

/**
 * CoinTile is one coin as a square tile with the mark at half its height, like
 * BrowserTools' tiles, and like them it lights up in the coin's own colour
 * under the pointer. The picked coin keeps that colour, with the accent's lift
 * around it. It is a component of its own because useTooltip is a hook.
 */
function CoinTile({
  coin,
  selected,
  showMark,
  showTicker,
  tickerOnHover,
  onPick,
}: {
  coin: CryptoCoin;
  selected: boolean;
  showMark: boolean;
  showTicker: boolean;
  tickerOnHover: boolean;
  onPick: () => void;
}) {
  const tip = useTooltip<HTMLButtonElement>(coin.name);
  // The button is an option in a listbox, so triggerProps' "note" role must go.
  const { role: _tipRole, tabIndex: _tipTabIndex, ...tipHoverProps } = tip.triggerProps;
  return (
    <>
      <button
        type="button"
        role="option"
        aria-selected={selected}
        aria-label={`${coin.symbol}, ${coin.name}`}
        onClick={onPick}
        style={coinColour(coin)}
        {...tipHoverProps}
        className={`glim-give-coin group ${showTicker ? 'glim-hue glim-hue-icon' : 'glim-hue'} ${
          selected ? 'glim-active glim-give-coin--own' : 'glim-brand-tile'
        }`}
      >
        {showMark && (
          // CSS overrides the svg's size attributes to half the tile.
          <span className="flex h-1/2 shrink-0 items-center justify-center [&>svg]:h-full [&>svg]:w-auto">
            <CoinMark coin={coin.id} size={22} />
          </span>
        )}
        {showTicker && (
          <span className={`glim-give-ticker ${tickerOnHover && !selected ? HIDDEN_TICKER : ''}`}>
            {coin.symbol}
          </span>
        )}
      </button>
      {tip.node}
    </>
  );
}
