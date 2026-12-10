import { css } from '@emotion/css';
import { T } from './landing-theme';
import {
  AlternatingFeatures,
  Community,
  DemoBand,
  Footer,
  Hero,
  InsightsCarousel,
  Manifesto,
  Navbar,
  Newsletter,
  OrbitSection,
  PreFooter,
  ProductGrid,
  TopBar,
} from './landing-sections';

export function LandingPage() {
  return (
    <div className={styles.root}>
      <noscript>
        <style>{'[data-reveal]{opacity:1!important;transform:none!important}'}</style>
      </noscript>
      <TopBar />
      <Navbar />
      <main className={styles.main}>
        <Hero />
        <AlternatingFeatures />
        <OrbitSection />
        <ProductGrid />
        <DemoBand />
        <InsightsCarousel />
        <Manifesto />
        <Community />
        <PreFooter />
        <Newsletter />
      </main>
      <Footer />
    </div>
  );
}

const styles = {
  root: css({
    minHeight: '100vh',
    background: T.color.white,
    color: T.color.black,
    fontFamily: T.fontSans,
    overflowX: 'hidden',
    '& *, & *::before, & *::after': { boxSizing: 'border-box' },
  }),
  main: css({ display: 'block' }),
};
