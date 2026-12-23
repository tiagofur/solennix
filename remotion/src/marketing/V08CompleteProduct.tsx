import React from 'react';
import {
  AbsoluteFill,
  Audio,
  Img,
  Sequence,
  interpolate,
  spring,
  staticFile,
  useCurrentFrame,
  useVideoConfig,
} from 'remotion';
import { TransitionSeries, linearTiming } from '@remotion/transitions';
import { fade } from '@remotion/transitions/fade';
import { slide } from '@remotion/transitions/slide';
import { SOCIAL_COLORS } from '../constants';
import { MARKETING_FONTS, MarketingCTA, PhoneFrame } from './common';
import type { V08CompleteProductProps } from '../schema';

const { cinzel, inter } = MARKETING_FONTS;

const SCREENSHOT_DIR = 'screenshots/product-complete-android';
const AUDIO_DIR = 'audio/v08';

export const V08_CompleteProduct: React.FC<V08CompleteProductProps> = ({
  productName = 'Barra de Churros y Helados',
  unitPrice = '$95.00',
  unitCost = '$18.00',
  fixedEventCost = '$60.00',
  url = 'solennix.com',
  includeVoiceover = true,
  includeMusic = true,
  includeSfx = true,
}) => {
  const { durationInFrames } = useVideoConfig();

  return (
    <AbsoluteFill
      style={{
        background: `linear-gradient(180deg, ${SOCIAL_COLORS.navyDark} 0%, ${SOCIAL_COLORS.navy} 55%, ${SOCIAL_COLORS.navyDark} 100%)`,
      }}
    >
      {includeMusic ? (
        <Audio
          src={staticFile(`${AUDIO_DIR}/music-ambient-bed.wav`)}
          volume={(f) => {
            const fadeIn = interpolate(f, [0, 18], [0, 1], { extrapolateRight: 'clamp' });
            const fadeOut = interpolate(
              f,
              [durationInFrames - 35, durationInFrames],
              [1, 0],
              { extrapolateLeft: 'clamp', extrapolateRight: 'clamp' },
            );
            const ctaSwell = interpolate(
              f,
              [durationInFrames - 220, durationInFrames - 180],
              [0.24, 0.36],
              { extrapolateLeft: 'clamp', extrapolateRight: 'clamp' },
            );
            return ctaSwell * fadeIn * fadeOut;
          }}
        />
      ) : null}

      <TransitionSeries>
        <TransitionSeries.Sequence durationInFrames={135}>
          <HookScene includeVoiceover={includeVoiceover} includeSfx={includeSfx} />
        </TransitionSeries.Sequence>

        <TransitionSeries.Transition
          presentation={fade()}
          timing={linearTiming({ durationInFrames: 10 })}
        />

        <TransitionSeries.Sequence durationInFrames={175}>
          <PhoneStepScene
            step={1}
            totalSteps={4}
            pill="PASO 1 · PRODUCTO BASE"
            caption="Define nombre, categoría y precio en segundos"
            screenshot={`${SCREENSHOT_DIR}/02-form-basic-info.png`}
            zoomFrom={1.0}
            zoomTo={1.09}
            panYFrom={0}
            panYTo={-28}
            badgeLabel={`${productName} · ${unitPrice}`}
            voiceoverFile={includeVoiceover ? `${AUDIO_DIR}/vo-02-step1.mp3` : undefined}
            includeSfx={includeSfx}
          />
        </TransitionSeries.Sequence>

        <TransitionSeries.Transition
          presentation={slide({ direction: 'from-right' })}
          timing={linearTiming({ durationInFrames: 10 })}
        />

        <TransitionSeries.Sequence durationInFrames={155}>
          <PhoneStepScene
            step={2}
            totalSteps={4}
            pill="PASO 2 · ÍTEMS DE STOCK"
            caption="Conecta tu inventario con costo unitario automático"
            screenshot={`${SCREENSHOT_DIR}/03-form-ingredients-stock.png`}
            zoomFrom={1.0}
            zoomTo={1.1}
            panYFrom={10}
            panYTo={-18}
            badgeLabel={`Costo unitario: ${unitCost} / pza`}
            voiceoverFile={includeVoiceover ? `${AUDIO_DIR}/vo-03-step2.mp3` : undefined}
            includeSfx={includeSfx}
          />
        </TransitionSeries.Sequence>

        <TransitionSeries.Transition
          presentation={slide({ direction: 'from-right' })}
          timing={linearTiming({ durationInFrames: 10 })}
        />

        <TransitionSeries.Sequence durationInFrames={165}>
          <DualPhoneStepScene
            step={3}
            totalSteps={4}
            pill="PASO 3 · MAQUINARIA Y EQUIPO"
            caption="Asigna freidora, hielera, insumos y staff"
            screenshotA={`${SCREENSHOT_DIR}/04-form-equipment-machinery.png`}
            screenshotB={`${SCREENSHOT_DIR}/05-form-supplies-staff.png`}
            switchFrame={78}
            badgeLabel={`Insumos: ${fixedEventCost} · Equipo 1`}
            voiceoverFile={includeVoiceover ? `${AUDIO_DIR}/vo-04-step3.mp3` : undefined}
            includeSfx={includeSfx}
          />
        </TransitionSeries.Sequence>

        <TransitionSeries.Transition
          presentation={fade()}
          timing={linearTiming({ durationInFrames: 10 })}
        />

        <TransitionSeries.Sequence durationInFrames={185}>
          <DualPhoneStepScene
            step={4}
            totalSteps={4}
            pill="RESULTADO · PRODUCTO COMPLETO"
            caption="Stock, maquinaria y margen listos para cotizar"
            screenshotA={`${SCREENSHOT_DIR}/06-product-detail-complete.png`}
            screenshotB={`${SCREENSHOT_DIR}/08-product-detail-equipment.png`}
            switchFrame={88}
            badgeLabel="Todo conectado. Cero sorpresas."
            highlightGold
            voiceoverFile={includeVoiceover ? `${AUDIO_DIR}/vo-05-result.mp3` : undefined}
            includeSfx={includeSfx}
          />
        </TransitionSeries.Sequence>

        <TransitionSeries.Transition
          presentation={fade()}
          timing={linearTiming({ durationInFrames: 10 })}
        />

        <TransitionSeries.Sequence durationInFrames={235}>
          <AbsoluteFill>
            {includeSfx ? (
              <>
                <Sequence from={0}>
                  <Audio src={staticFile(`${AUDIO_DIR}/sfx-whoosh.wav`)} volume={0.38} />
                </Sequence>
                <Sequence from={54}>
                  <Audio src={staticFile(`${AUDIO_DIR}/sfx-chime.wav`)} volume={0.42} />
                </Sequence>
              </>
            ) : null}
            {includeVoiceover ? (
              <Sequence from={10}>
                <Audio src={staticFile(`${AUDIO_DIR}/vo-06-cta.mp3`)} volume={1.0} />
              </Sequence>
            ) : null}
            <MarketingCTA
              accent="Tu talento crea. Solennix organiza."
              headline="Cada producto bajo control."
              subheadline="Stock, maquinaria y costos en una sola app."
              url={url}
            />
          </AbsoluteFill>
        </TransitionSeries.Sequence>
      </TransitionSeries>
    </AbsoluteFill>
  );
};

const HookScene: React.FC<{ includeVoiceover: boolean; includeSfx: boolean }> = ({
  includeVoiceover,
  includeSfx,
}) => {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();

  const titleOpacity = interpolate(frame, [0, 12], [0, 1], { extrapolateRight: 'clamp' });
  const titleY = interpolate(frame, [0, 14], [24, 0], { extrapolateRight: 'clamp' });

  const chaosItems = [
    { text: 'Excel suelto', delay: 14 },
    { text: '¿Alcanza el stock?', delay: 26 },
    { text: '¿Falta la freidora?', delay: 38 },
  ];

  return (
    <AbsoluteFill
      style={{
        alignItems: 'center',
        justifyContent: 'center',
        padding: '0 84px',
        textAlign: 'center',
      }}
    >
      {includeVoiceover ? (
        <Sequence from={6}>
          <Audio src={staticFile(`${AUDIO_DIR}/vo-01-hook.mp3`)} volume={1.0} />
        </Sequence>
      ) : null}

      {includeSfx
        ? chaosItems.map((item) => (
            <Sequence key={`sfx-${item.delay}`} from={item.delay}>
              <Audio src={staticFile(`${AUDIO_DIR}/sfx-pop.wav`)} volume={0.5} />
            </Sequence>
          ))
        : null}

      <div
        style={{
          fontFamily: inter,
          fontSize: 22,
          fontWeight: 700,
          letterSpacing: 3.5,
          textTransform: 'uppercase',
          color: SOCIAL_COLORS.gold,
          marginBottom: 28,
          opacity: interpolate(frame, [0, 10], [0, 1], { extrapolateRight: 'clamp' }),
        }}
      >
        ANTES DE COTIZAR TU PRÓXIMO EVENTO
      </div>

      <div
        style={{
          fontFamily: cinzel,
          fontSize: 56,
          fontWeight: 700,
          lineHeight: 1.18,
          color: SOCIAL_COLORS.cream,
          marginBottom: 46,
          opacity: titleOpacity,
          transform: `translateY(${titleY}px)`,
        }}
      >
        ¿Sabes cuánto cuesta
        <br />
        y qué maquinaria lleva
        <br />
        cada servicio?
      </div>

      <div
        style={{
          display: 'flex',
          flexDirection: 'column',
          gap: 18,
          width: '100%',
          maxWidth: 660,
          alignItems: 'center',
        }}
      >
        {chaosItems.map((item) => {
          const s = spring({
            frame: Math.max(0, frame - item.delay),
            fps,
            config: { damping: 15, stiffness: 200 },
          });
          const opacity = interpolate(frame, [item.delay, item.delay + 8], [0, 1], {
            extrapolateRight: 'clamp',
          });
          return (
            <div
              key={item.text}
              style={{
                width: '100%',
                padding: '20px 28px',
                borderRadius: 20,
                background: 'rgba(255, 255, 255, 0.06)',
                border: '1px solid rgba(196, 162, 101, 0.35)',
                color: SOCIAL_COLORS.cream,
                fontFamily: inter,
                fontSize: 28,
                fontWeight: 600,
                opacity,
                transform: `scale(${0.86 + s * 0.14})`,
              }}
            >
              {item.text}
            </div>
          );
        })}
      </div>
    </AbsoluteFill>
  );
};

type PhoneStepSceneProps = {
  step: number;
  totalSteps: number;
  pill: string;
  caption: string;
  screenshot: string;
  zoomFrom: number;
  zoomTo: number;
  panYFrom: number;
  panYTo: number;
  badgeLabel: string;
  voiceoverFile?: string;
  includeSfx: boolean;
};

const PhoneStepScene: React.FC<PhoneStepSceneProps> = ({
  step,
  totalSteps,
  pill,
  caption,
  screenshot,
  zoomFrom,
  zoomTo,
  panYFrom,
  panYTo,
  badgeLabel,
  voiceoverFile,
  includeSfx,
}) => {
  const frame = useCurrentFrame();
  const { fps, durationInFrames } = useVideoConfig();

  const enter = spring({ frame, fps, config: { damping: 22, stiffness: 160 } });
  const zoom = interpolate(frame, [0, durationInFrames - 10], [zoomFrom, zoomTo], {
    extrapolateRight: 'clamp',
  });
  const panY = interpolate(frame, [0, durationInFrames - 10], [panYFrom, panYTo], {
    extrapolateRight: 'clamp',
  });

  return (
    <StepLayout
      step={step}
      totalSteps={totalSteps}
      pill={pill}
      caption={caption}
      badgeLabel={badgeLabel}
      enter={enter}
      voiceoverFile={voiceoverFile}
      includeSfx={includeSfx}
    >
      <Img
        src={staticFile(screenshot)}
        style={{
          width: '100%',
          height: '100%',
          objectFit: 'cover',
          transform: `scale(${zoom}) translateY(${panY}px)`,
        }}
      />
    </StepLayout>
  );
};

type DualPhoneStepSceneProps = {
  step: number;
  totalSteps: number;
  pill: string;
  caption: string;
  screenshotA: string;
  screenshotB: string;
  switchFrame: number;
  badgeLabel: string;
  highlightGold?: boolean;
  voiceoverFile?: string;
  includeSfx: boolean;
};

const DualPhoneStepScene: React.FC<DualPhoneStepSceneProps> = ({
  step,
  totalSteps,
  pill,
  caption,
  screenshotA,
  screenshotB,
  switchFrame,
  badgeLabel,
  highlightGold = false,
  voiceoverFile,
  includeSfx,
}) => {
  const frame = useCurrentFrame();
  const { fps, durationInFrames } = useVideoConfig();

  const enter = spring({ frame, fps, config: { damping: 22, stiffness: 160 } });
  const blend = interpolate(frame, [switchFrame - 6, switchFrame + 6], [0, 1], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  });
  const zoom = interpolate(frame, [0, durationInFrames - 10], [1.0, 1.07], {
    extrapolateRight: 'clamp',
  });

  return (
    <StepLayout
      step={step}
      totalSteps={totalSteps}
      pill={pill}
      caption={caption}
      badgeLabel={badgeLabel}
      enter={enter}
      highlightGold={highlightGold}
      voiceoverFile={voiceoverFile}
      includeSfx={includeSfx}
      switchFrame={switchFrame}
    >
      <Img
        src={staticFile(screenshotA)}
        style={{
          position: 'absolute',
          inset: 0,
          width: '100%',
          height: '100%',
          objectFit: 'cover',
          transform: `scale(${zoom})`,
          opacity: 1 - blend,
        }}
      />
      <Img
        src={staticFile(screenshotB)}
        style={{
          position: 'absolute',
          inset: 0,
          width: '100%',
          height: '100%',
          objectFit: 'cover',
          transform: `scale(${zoom})`,
          opacity: blend,
        }}
      />
    </StepLayout>
  );
};

type StepLayoutProps = {
  step: number;
  totalSteps: number;
  pill: string;
  caption: string;
  badgeLabel: string;
  enter: number;
  highlightGold?: boolean;
  voiceoverFile?: string;
  includeSfx: boolean;
  switchFrame?: number;
  children: React.ReactNode;
};

const StepLayout: React.FC<StepLayoutProps> = ({
  step,
  totalSteps,
  pill,
  caption,
  badgeLabel,
  enter,
  highlightGold = false,
  voiceoverFile,
  includeSfx,
  switchFrame,
  children,
}) => {
  const frame = useCurrentFrame();
  const captionOpacity = interpolate(frame, [6, 18], [0, 1], { extrapolateRight: 'clamp' });

  return (
    <AbsoluteFill style={{ alignItems: 'center' }}>
      {includeSfx ? (
        <>
          <Sequence from={0}>
            <Audio src={staticFile(`${AUDIO_DIR}/sfx-whoosh.wav`)} volume={0.42} />
          </Sequence>
          <Sequence from={14}>
            <Audio
              src={staticFile(`${AUDIO_DIR}/${highlightGold ? 'sfx-chime.wav' : 'sfx-pop.wav'}`)}
              volume={highlightGold ? 0.58 : 0.48}
            />
          </Sequence>
          {switchFrame ? (
            <Sequence from={switchFrame}>
              <Audio src={staticFile(`${AUDIO_DIR}/sfx-pop.wav`)} volume={0.4} />
            </Sequence>
          ) : null}
        </>
      ) : null}

      {voiceoverFile ? (
        <Sequence from={10}>
          <Audio src={staticFile(voiceoverFile)} volume={1.0} />
        </Sequence>
      ) : null}

      {/* Top progress bars */}
      <div
        style={{
          position: 'absolute',
          top: 56,
          left: 80,
          right: 80,
          display: 'flex',
          gap: 10,
        }}
      >
        {Array.from({ length: totalSteps }).map((_, idx) => (
          <div
            key={idx}
            style={{
              flex: 1,
              height: 6,
              borderRadius: 999,
              background: idx < step ? SOCIAL_COLORS.gold : 'rgba(245, 240, 232, 0.2)',
            }}
          />
        ))}
      </div>

      {/* Step pill */}
      <div
        style={{
          position: 'absolute',
          top: 92,
          padding: '12px 26px',
          borderRadius: 999,
          background: 'rgba(196, 162, 101, 0.16)',
          border: `1.5px solid ${SOCIAL_COLORS.gold}`,
          fontFamily: inter,
          fontSize: 22,
          fontWeight: 800,
          letterSpacing: 2.2,
          color: SOCIAL_COLORS.goldLight,
          opacity: interpolate(frame, [0, 10], [0, 1], { extrapolateRight: 'clamp' }),
        }}
      >
        {pill}
      </div>

      {/* Phone container — 610x1320 fits 1080x2424 cleanly with safe zones */}
      <div
        style={{
          position: 'absolute',
          top: 176,
          transform: `translateY(${(1 - enter) * 40}px) scale(${0.94 + enter * 0.06})`,
        }}
      >
        <PhoneFrame width={610} height={1320}>
          {children}
        </PhoneFrame>
      </div>

      {/* Floating proof badge above bottom caption */}
      <div
        style={{
          position: 'absolute',
          top: 1468,
          padding: '14px 28px',
          borderRadius: 18,
          background: highlightGold ? SOCIAL_COLORS.gold : SOCIAL_COLORS.cream,
          color: SOCIAL_COLORS.navyDark,
          fontFamily: inter,
          fontSize: 25,
          fontWeight: 800,
          boxShadow: '0 18px 44px rgba(0, 0, 0, 0.42)',
          border: `2px solid ${SOCIAL_COLORS.gold}`,
          opacity: interpolate(frame, [14, 24], [0, 1], { extrapolateRight: 'clamp' }),
        }}
      >
        {badgeLabel}
      </div>

      {/* Mute-first burned-in caption inside 9:16 safe zone */}
      <div
        style={{
          position: 'absolute',
          bottom: 245,
          left: 90,
          right: 90,
          textAlign: 'center',
          opacity: captionOpacity,
        }}
      >
        <div
          style={{
            display: 'inline-block',
            padding: '18px 30px',
            borderRadius: 22,
            background: 'rgba(15, 26, 46, 0.92)',
            border: '1px solid rgba(245, 240, 232, 0.16)',
            fontFamily: inter,
            fontSize: 31,
            fontWeight: 700,
            lineHeight: 1.28,
            color: SOCIAL_COLORS.cream,
          }}
        >
          {caption}
        </div>
      </div>
    </AbsoluteFill>
  );
};
