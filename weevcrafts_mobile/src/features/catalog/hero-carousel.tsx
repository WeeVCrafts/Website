import Feather from '@expo/vector-icons/Feather';
import { Image } from 'expo-image';
import { type ComponentRef, useEffect, useRef, useState } from 'react';
import {
  AccessibilityInfo,
  Pressable,
  ScrollView,
  StyleSheet,
  Text,
  View,
  useWindowDimensions,
  type NativeScrollEvent,
  type NativeSyntheticEvent,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { productImageURL, type PublicHeroMotion, type PublicHeroSlide } from '@/api/catalog';
import { hapticLight } from '@/platform/haptics';
import { colors, fonts } from '@/ui/theme';

const DEFAULT_HERO_SLIDES: PublicHeroSlide[] = [
  {
    id: 'craft',
    kicker: 'HANDMADE · AUTHENTIC · MEANINGFUL',
    title: 'Crafted in India. Made to be cherished.',
    text: 'Discover handmade pieces from independent Indian makers — timeless crafts and richer homes.',
    image: '/assets/images/customer/craft-banner.webp',
    mobile_image: '/assets/images/customer/craft-mobile-banner.webp',
    alt: 'Handcrafted pottery in warm natural tones',
    button: { label: 'Shop collections', url: '/products' },
  },
  {
    id: 'textiles',
    kicker: 'HANDLOOM HERITAGE',
    title: 'Woven for everyday moments.',
    text: 'Explore handwoven textiles from independent Indian makers.',
    image: '/assets/images/customer/textiles-banner.webp',
    alt: 'Handwoven textiles beside a wooden loom',
    button: { label: 'Explore textiles', url: '/products?category=textiles' },
  },
  {
    id: 'living',
    kicker: 'ARTISAN HOME & LIVING',
    title: 'Objects with a little more meaning.',
    text: 'Find handmade pieces for the spaces you love.',
    image: '/assets/images/customer/living-banner.webp',
    alt: 'Handcrafted objects in a sunlit Indian home',
    button: { label: 'Explore home & living', url: '/products?category=home' },
  },
  {
    id: 'gifts',
    kicker: 'THOUGHTFUL KEEPSAKES',
    title: 'Gifts with a handmade heart.',
    text: 'Curated gifts and ceramics to mark the moments that matter.',
    image: '/assets/images/customer/gifts-banner.webp',
    alt: 'Wrapped gifts, ceramics and a wooden keepsake box',
    button: { label: 'Discover gifts', url: '/products?category=gifts' },
  },
  {
    id: 'metalwork',
    kicker: 'BRASS & METALWORK',
    title: 'Traditions that shine.',
    text: 'Discover handcrafted brass lamps and metalwork for meaningful spaces.',
    image: '/assets/images/customer/metalwork-banner.webp',
    alt: 'Brass lamps and metalwork in a sunlit interior',
    button: { label: 'Explore metalwork', url: '/products?category=brass-metalwork' },
  },
];

function resolveDelayMs(motion?: PublicHeroMotion): number {
  const sec = Number(motion?.interval ?? 0);
  if (sec >= 3 && sec <= 12) return sec * 1000;
  return 3800;
}

export function HeroBannerCarousel({
  slides,
  motion,
  onNavigateUrl,
}: {
  slides?: PublicHeroSlide[];
  motion?: PublicHeroMotion;
  onNavigateUrl: (url: string) => void;
}) {
  const { width } = useWindowDimensions();
  const insets = useSafeAreaInsets();
  const horizontalPadding = Math.max(12, insets.left + 8, insets.right + 8);
  const fallbackWidth = Math.max(240, Math.min(width, 960) - horizontalPadding * 2);
  const [measuredWidth, setMeasuredWidth] = useState(0);
  const cardWidth = measuredWidth > 0 ? measuredWidth : fallbackWidth;

  const items = slides && slides.length > 0 ? slides : DEFAULT_HERO_SLIDES;
  const scrollRef = useRef<ComponentRef<typeof ScrollView>>(null);
  const [activeIndex, setActiveIndex] = useState(0);
  const [reduceMotion, setReduceMotion] = useState(false);
  const [interacting, setInteracting] = useState(false);
  const activeRef = useRef(0);

  useEffect(() => {
    activeRef.current = activeIndex;
  }, [activeIndex]);

  useEffect(() => {
    let mounted = true;
    AccessibilityInfo.isReduceMotionEnabled()
      .then((enabled) => {
        if (mounted) setReduceMotion(Boolean(enabled));
      })
      .catch(() => {});
    const sub = AccessibilityInfo.addEventListener?.('reduceMotionChanged', (enabled) => {
      setReduceMotion(Boolean(enabled));
    });
    return () => {
      mounted = false;
      sub?.remove?.();
    };
  }, []);

  const delayMs = resolveDelayMs(motion);
  const autoPlay = items.length > 1 && !motion?.manual && !reduceMotion && !interacting && cardWidth > 0;

  useEffect(() => {
    if (!autoPlay) return;
    const timer = setInterval(() => {
      const next = (activeRef.current + 1) % items.length;
      activeRef.current = next;
      setActiveIndex(next);
      scrollRef.current?.scrollTo({ x: next * cardWidth, animated: true });
    }, delayMs);
    return () => clearInterval(timer);
  }, [autoPlay, cardWidth, delayMs, items.length]);

  const handleMomentumEnd = (event: NativeSyntheticEvent<NativeScrollEvent>) => {
    setInteracting(false);
    if (cardWidth <= 0) return;
    const index = Math.round(event.nativeEvent.contentOffset.x / cardWidth);
    const bounded = Math.max(0, Math.min(items.length - 1, index));
    activeRef.current = bounded;
    setActiveIndex(bounded);
  };

  if (items.length === 0) return null;

  return (
    <View
      style={styles.wrap}
      onLayout={(e) => {
        const w = Math.floor(e.nativeEvent.layout.width);
        if (w > 0 && w !== measuredWidth) setMeasuredWidth(w);
      }}
    >
      <ScrollView
        ref={scrollRef}
        horizontal
        pagingEnabled
        showsHorizontalScrollIndicator={false}
        decelerationRate="fast"
        scrollEventThrottle={16}
        onScrollBeginDrag={() => setInteracting(true)}
        onScrollEndDrag={() => setInteracting(false)}
        onMomentumScrollEnd={handleMomentumEnd}
        style={{ width: cardWidth }}
        accessibilityLabel="Featured craft collections carousel"
      >
        {items.map((slide, index) => {
          const imageUri = productImageURL(slide.mobile_image || slide.image, 960);
          return (
            <View
              key={slide.id || String(index)}
              style={[styles.card, { width: cardWidth }]}
            >
              <Pressable
                accessibilityRole="button"
                accessibilityLabel={`${slide.title}. ${slide.button?.label ?? 'Explore'}`}
                onPress={() => {
                  hapticLight();
                  onNavigateUrl(slide.button?.url || '/products');
                }}
                style={styles.imagePanel}
              >
                {imageUri ? (
                  <Image
                    source={{ uri: imageUri }}
                    style={styles.bgImage}
                    contentFit="cover"
                    transition={250}
                    accessibilityLabel={slide.alt || slide.title}
                  />
                ) : null}
              </Pressable>
              <View pointerEvents="none" style={styles.copyPanel} />
              <View style={styles.cardInner}>
                <View style={styles.topRow}>
                  <View style={styles.kickerPill}>
                    <Text numberOfLines={1} style={styles.kickerText}>
                      {slide.kicker || 'HANDMADE · AUTHENTIC · MEANINGFUL'}
                    </Text>
                  </View>
                  {items.length > 1 ? (
                    <View style={styles.counterPill}>
                      <Text style={styles.counterText}>
                        {index + 1} / {items.length}
                      </Text>
                    </View>
                  ) : null}
                </View>

                <View style={styles.copyBlock}>
                  <Pressable
                    accessibilityRole="button"
                    onPress={() => {
                      hapticLight();
                      onNavigateUrl(slide.button?.url || '/products');
                    }}
                  >
                    <Text numberOfLines={2} style={styles.title}>
                      {slide.title}
                    </Text>
                    <Text numberOfLines={2} style={styles.subtitle}>
                      {slide.text}
                    </Text>
                  </Pressable>
                  <View style={styles.ctaRow}>
                    <Pressable
                      accessibilityRole="button"
                      style={({ pressed }) => [styles.ctaButton, pressed && { opacity: 0.85 }]}
                      onPress={() => {
                        hapticLight();
                        onNavigateUrl(slide.button?.url || '/products');
                      }}
                    >
                      <Text style={styles.ctaLabel}>{slide.button?.label || 'Shop collections'}</Text>
                      <Feather name="arrow-right" size={14} color={colors.surface} aria-hidden />
                    </Pressable>
                    {slide.secondary?.url && slide.secondary?.label ? (
                      <Pressable
                        accessibilityRole="button"
                        style={({ pressed }) => [styles.secondaryCta, pressed && { opacity: 0.78 }]}
                        onPress={() => {
                          hapticLight();
                          onNavigateUrl(slide.secondary?.url ?? '/products');
                        }}
                      >
                        <Text style={styles.secondaryCtaLabel}>{slide.secondary.label}</Text>
                      </Pressable>
                    ) : null}
                  </View>
                </View>
              </View>
            </View>
          );
        })}
      </ScrollView>

      {items.length > 1 ? (
        <View style={styles.dotsRow} accessibilityLabel="Slide indicators">
          {items.map((slide, i) => {
            const active = i === activeIndex;
            return (
              <Pressable
                key={slide.id || String(i)}
                accessibilityRole="button"
                accessibilityLabel={`Show slide ${i + 1} of ${items.length}`}
                accessibilityState={{ selected: active }}
                hitSlop={8}
                onPress={() => {
                  hapticLight();
                  activeRef.current = i;
                  setActiveIndex(i);
                  scrollRef.current?.scrollTo({ x: i * cardWidth, animated: true });
                }}
                style={[styles.dot, active && styles.dotActive]}
              />
            );
          })}
        </View>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: {
    gap: 8,
    paddingBottom: 2,
  },
  card: {
    height: 196,
    borderRadius: 16,
    overflow: 'hidden',
    backgroundColor: colors.surface,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: colors.border,
  },
  imagePanel: {
    position: 'absolute',
    top: 0,
    right: 0,
    bottom: 0,
    width: '52%',
    backgroundColor: colors.imagePlaceholder,
  },
  bgImage: {
    width: '100%',
    height: '100%',
  },
  copyPanel: {
    position: 'absolute',
    top: 0,
    bottom: 0,
    left: 0,
    width: '70%',
    backgroundColor: colors.surface,
    borderTopRightRadius: 58,
    borderBottomRightRadius: 58,
  },
  cardInner: {
    flex: 1,
    justifyContent: 'space-between',
    padding: 16,
    width: '70%',
    zIndex: 1,
  },
  topRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: 8,
  },
  kickerPill: {
    maxWidth: '78%',
    paddingVertical: 2,
  },
  kickerText: {
    color: colors.clay,
    fontFamily: fonts.strong,
    fontSize: 9.5,
    letterSpacing: 0.7,
  },
  counterPill: {
    backgroundColor: colors.surfaceSoft,
    borderRadius: 999,
    paddingHorizontal: 9,
    paddingVertical: 4,
  },
  counterText: {
    color: colors.forest,
    fontFamily: fonts.strong,
    fontSize: 10.5,
  },
  copyBlock: {
    gap: 5,
  },
  title: {
    color: colors.forest,
    fontFamily: fonts.title,
    fontSize: 20,
    lineHeight: 24,
  },
  subtitle: {
    color: colors.muted,
    fontFamily: fonts.body,
    fontSize: 12.5,
    lineHeight: 17,
  },
  ctaRow: {
    paddingTop: 4,
    flexDirection: 'row',
    alignItems: 'center',
    flexWrap: 'wrap',
    gap: 10,
  },
  ctaButton: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    backgroundColor: colors.forest,
    borderRadius: 999,
    paddingHorizontal: 14,
    paddingVertical: 7,
  },
  ctaLabel: {
    color: colors.surface,
    fontFamily: fonts.strong,
    fontSize: 12.5,
  },
  secondaryCta: {
    minHeight: 34,
    justifyContent: 'center',
    paddingHorizontal: 12,
    paddingVertical: 6,
    borderRadius: 999,
    backgroundColor: colors.surface,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: colors.border,
  },
  secondaryCtaLabel: {
    color: colors.forest,
    fontFamily: fonts.strong,
    fontSize: 12,
  },
  dotsRow: {
    flexDirection: 'row',
    justifyContent: 'center',
    alignItems: 'center',
    gap: 6,
  },
  dot: {
    width: 6,
    height: 6,
    borderRadius: 3,
    backgroundColor: colors.border,
  },
  dotActive: {
    width: 18,
    backgroundColor: colors.forest,
  },
});
