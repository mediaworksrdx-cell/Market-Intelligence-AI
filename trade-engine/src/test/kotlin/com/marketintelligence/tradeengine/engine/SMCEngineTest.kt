package com.marketintelligence.tradeengine.engine

import com.marketintelligence.tradeengine.models.Candle
import org.junit.Assert.*
import org.junit.Test

class SMCEngineTest {

    @Test
    fun testSMCEngineDoesNotThrowArithmeticExceptionOnRepeatingDecimals() {
        val engine = SMCEngine()
        val now = System.currentTimeMillis()
        val step = 60_000L

        val candles = (0 until 30).map { i ->
            val basePrice = 100.0 + (i % 5) * 1.333333333333333
            Candle(
                symbol = "NIFTY",
                timeframe = "1m",
                openTime = now + i * step,
                open = basePrice,
                high = basePrice + 2.11111111111111,
                low = basePrice - 1.77777777777777,
                close = basePrice + 0.55555555555555,
                volume = 1500.0 + i * 33.333,
                closeTime = now + (i + 1) * step,
                isClosed = true
            )
        }

        val result = engine.analyze(candles)
        assertNotNull(result)
        assertNotNull(result.bias)
        assertNotNull(result.explanation)
        assertNotNull(result.fairValueGaps)
        assertNotNull(result.breakerBlocks)
        assertNotNull(result.setups)
    }

    @Test
    fun testSMCEngineWithInsufficientCandlesReturnsRanging() {
        val engine = SMCEngine()
        val candles = listOf(
            Candle("BTC", "1m", 1000L, 100.0, 105.0, 95.0, 102.0, 50.0, 2000L, true)
        )
        val result = engine.analyze(candles)
        assertEquals(MarketBias.RANGING, result.bias)
        assertTrue(result.swingPoints.isEmpty())
        assertTrue(result.setups.isEmpty())
    }

    @Test
    fun testBullishFVGConsequentEncroachmentAccuracy() {
        val engine = SMCEngine()
        val now = System.currentTimeMillis()
        val step = 60_000L

        // Construct clear Bullish FVG where candle 2 low > candle 0 high
        val candles = listOf(
            Candle("SPX", "1m", now, 100.0, 105.0, 99.0, 104.0, 100.0, now + step, true),
            Candle("SPX", "1m", now + step, 104.0, 120.0, 103.5, 118.0, 200.0, now + 2 * step, true),
            Candle("SPX", "1m", now + 2 * step, 118.0, 125.0, 110.0, 122.0, 150.0, now + 3 * step, true),
            // Padding to satisfy swing requirements
            Candle("SPX", "1m", now + 3 * step, 122.0, 124.0, 119.0, 121.0, 100.0, now + 4 * step, true),
            Candle("SPX", "1m", now + 4 * step, 121.0, 123.0, 118.0, 120.0, 100.0, now + 5 * step, true),
            Candle("SPX", "1m", now + 5 * step, 120.0, 122.0, 117.0, 119.0, 100.0, now + 6 * step, true),
            Candle("SPX", "1m", now + 6 * step, 119.0, 121.0, 116.0, 118.0, 100.0, now + 7 * step, true)
        )

        val result = engine.analyze(candles)
        val bullFvg = result.fairValueGaps.firstOrNull { it.direction == FVGDirection.BULLISH }
        assertNotNull(bullFvg)
        assertEquals(110.0, bullFvg!!.top, 0.001)
        assertEquals(105.0, bullFvg.bottom, 0.001)
        assertEquals(107.5, bullFvg.cePrice, 0.001) // 50% Consequent Encroachment
    }
}
