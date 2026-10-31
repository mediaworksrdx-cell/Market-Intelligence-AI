package com.marketintelligence.tradeengine.engine

import com.marketintelligence.tradeengine.models.Candle
import java.math.BigDecimal
import kotlin.math.abs
import kotlin.math.max
import kotlin.math.min

class SMCEngine {

    private val swingPointLookback = 3
    private val liquidityThreshold = BigDecimal("0.0015")
    private val mathContext = java.math.MathContext(8, java.math.RoundingMode.HALF_UP)

    fun analyze(candles: List<Candle>): SMCAnalysisResult {
        val emptyExplanation = ExplanationComponent("SMC Study", "Insufficient data", emptyMap())
        val fvgs = findFairValueGaps(candles)

        if (candles.size < swingPointLookback * 2 + 1) {
            return SMCAnalysisResult(
                bias = MarketBias.RANGING,
                swingPoints = emptyList(),
                structureEvents = emptyList(),
                orderBlocks = emptyList(),
                liquidityZones = emptyList(),
                premiumDiscountZone = null,
                explanation = emptyExplanation,
                fairValueGaps = fvgs,
                breakerBlocks = emptyList(),
                liquiditySweeps = emptyList(),
                setups = emptyList()
            )
        }

        val swingPoints = findSwingPoints(candles)
        if (swingPoints.size < 2) {
            return SMCAnalysisResult(
                bias = MarketBias.RANGING,
                swingPoints = swingPoints,
                structureEvents = emptyList(),
                orderBlocks = emptyList(),
                liquidityZones = emptyList(),
                premiumDiscountZone = null,
                explanation = emptyExplanation,
                fairValueGaps = fvgs,
                breakerBlocks = emptyList(),
                liquiditySweeps = emptyList(),
                setups = emptyList()
            )
        }

        val (bias, structureEvents) = determineStructureAndBias(swingPoints)
        val orderBlocks = findOrderBlocks(candles, structureEvents)
        val breakers = findBreakerBlocks(candles, orderBlocks)
        val sweeps = findLiquiditySweeps(candles, swingPoints)
        val liquidityZones = findLiquidityZones(swingPoints)
        val pdZone = calculatePDZone(swingPoints)

        val setups = generateSetups(
            candles = candles,
            bias = bias,
            swingPoints = swingPoints,
            orderBlocks = orderBlocks,
            fvgs = fvgs,
            breakers = breakers,
            sweeps = sweeps,
            pdZone = pdZone
        )

        val explanation = ExplanationComponent(
            componentName = "Market Structure (SMC)",
            reasoning = "Institutional bias identified as ${bias.name} following ${structureEvents.lastOrNull()?.type?.name ?: "consolidation"}.",
            details = mapOf(
                "Bias" to bias.name,
                "Last Event" to (structureEvents.lastOrNull()?.let { "${it.type} @ ${it.price}" } ?: "None"),
                "Liquidity Pools" to "${liquidityZones.size} Zones",
                "Range Position" to if (pdZone != null && candles.last().close > pdZone.equilibrium.toDouble()) "PREMIUM" else "DISCOUNT",
                "Active Setups" to "${setups.size} Institutional Setups"
            )
        )

        return SMCAnalysisResult(
            bias = bias,
            swingPoints = swingPoints,
            structureEvents = structureEvents,
            orderBlocks = orderBlocks,
            liquidityZones = liquidityZones,
            premiumDiscountZone = pdZone,
            explanation = explanation,
            fairValueGaps = fvgs,
            breakerBlocks = breakers,
            liquiditySweeps = sweeps,
            setups = setups
        )
    }

    private fun findSwingPoints(candles: List<Candle>): List<SwingPoint> {
        val points = mutableListOf<SwingPoint>()
        for (i in swingPointLookback until candles.size - swingPointLookback) {
            val center = candles[i]
            val leftWindow = candles.subList(i - swingPointLookback, i)
            val rightWindow = candles.subList(i + 1, i + 1 + swingPointLookback)

            val isSwingHigh = leftWindow.all { it.high <= center.high } && rightWindow.all { it.high < center.high }
            val isSwingLow = leftWindow.all { it.low >= center.low } && rightWindow.all { it.low > center.low }

            if (isSwingHigh) {
                points.add(SwingPoint(SwingType.HIGH, BigDecimal.valueOf(center.high), center.openTime))
            } else if (isSwingLow) {
                points.add(SwingPoint(SwingType.LOW, BigDecimal.valueOf(center.low), center.openTime))
            }
        }
        return points
    }

    private fun determineStructureAndBias(swingPoints: List<SwingPoint>): Pair<MarketBias, List<MarketStructureEvent>> {
        val events = mutableListOf<MarketStructureEvent>()
        if (swingPoints.size < 3) return MarketBias.RANGING to events

        var lastHigh = swingPoints.firstOrNull { it.type == SwingType.HIGH } ?: return MarketBias.RANGING to events
        var lastLow = swingPoints.firstOrNull { it.type == SwingType.LOW } ?: return MarketBias.RANGING to events

        var isUptrend: Boolean? = null

        for (point in swingPoints) {
            if (point.type == SwingType.HIGH) {
                if (point.price > lastHigh.price) {
                    if (isUptrend == true) {
                        events.add(MarketStructureEvent(EventType.BOS, point.timestamp, point.price, lastHigh.timestamp))
                    } else {
                        events.add(MarketStructureEvent(EventType.CHoCH, point.timestamp, point.price, lastHigh.timestamp))
                        isUptrend = true
                    }
                }
                lastHigh = point
            } else {
                if (point.price < lastLow.price) {
                    if (isUptrend == false) {
                        events.add(MarketStructureEvent(EventType.BOS, point.timestamp, point.price, lastLow.timestamp))
                    } else {
                        events.add(MarketStructureEvent(EventType.CHoCH, point.timestamp, point.price, lastLow.timestamp))
                        isUptrend = false
                    }
                }
                lastLow = point
            }
        }

        val bias = when (isUptrend) {
            true -> MarketBias.BULLISH
            false -> MarketBias.BEARISH
            null -> MarketBias.RANGING
        }
        return bias to events
    }

    private fun findOrderBlocks(candles: List<Candle>, events: List<MarketStructureEvent>): List<OrderBlock> {
        val obs = mutableListOf<OrderBlock>()
        val candleMap by lazy { candles.associateBy { it.openTime } }

        for (event in events.filter { it.type == EventType.BOS || it.type == EventType.CHoCH }) {
            val eventCandle = candleMap[event.timestamp] ?: continue
            val candleIndex = candles.indexOf(eventCandle)
            if (candleIndex < 2) continue

            if (eventCandle.close > eventCandle.open) {
                val obCandle = findLastOpposingCandle(candles, candleIndex, isBullishSearch = false)
                if (obCandle != null) {
                    val obIndex = candles.indexOf(obCandle)
                    if (obIndex >= 0 && isImpulsiveMove(candles, obIndex)) {
                        obs.add(OrderBlock(FVGDirection.BULLISH, BigDecimal.valueOf(obCandle.high), BigDecimal.valueOf(obCandle.low), obCandle.openTime))
                    }
                }
            } else {
                val obCandle = findLastOpposingCandle(candles, candleIndex, isBullishSearch = true)
                if (obCandle != null) {
                    val obIndex = candles.indexOf(obCandle)
                    if (obIndex >= 0 && isImpulsiveMove(candles, obIndex)) {
                        obs.add(OrderBlock(FVGDirection.BEARISH, BigDecimal.valueOf(obCandle.high), BigDecimal.valueOf(obCandle.low), obCandle.openTime))
                    }
                }
            }
        }
        return obs
    }

    private fun findFairValueGaps(candles: List<Candle>): List<FairValueGap> {
        val fvgs = mutableListOf<FairValueGap>()
        if (candles.size < 3) return fvgs

        for (i in 2 until candles.size) {
            val c0 = candles[i - 2]
            val c2 = candles[i]

            // Bullish FVG
            if (c2.low > c0.high) {
                val top = c2.low
                val bottom = c0.high
                val ce = (top + bottom) / 2.0
                var mitigated = false
                for (j in (i + 1) until candles.size) {
                    if (candles[j].low <= ce) {
                        mitigated = true
                        break
                    }
                }
                fvgs.add(
                    FairValueGap(
                        id = "FVG-BULL-$i",
                        direction = FVGDirection.BULLISH,
                        top = top,
                        bottom = bottom,
                        cePrice = ce,
                        candleIndex = i,
                        timestamp = c2.openTime,
                        isMitigated = mitigated
                    )
                )
            }
            // Bearish FVG
            else if (c2.high < c0.low) {
                val top = c0.low
                val bottom = c2.high
                val ce = (top + bottom) / 2.0
                var mitigated = false
                for (j in (i + 1) until candles.size) {
                    if (candles[j].high >= ce) {
                        mitigated = true
                        break
                    }
                }
                fvgs.add(
                    FairValueGap(
                        id = "FVG-BEAR-$i",
                        direction = FVGDirection.BEARISH,
                        top = top,
                        bottom = bottom,
                        cePrice = ce,
                        candleIndex = i,
                        timestamp = c2.openTime,
                        isMitigated = mitigated
                    )
                )
            }
        }
        return fvgs
    }

    private fun findBreakerBlocks(candles: List<Candle>, orderBlocks: List<OrderBlock>): List<BreakerBlock> {
        val breakers = mutableListOf<BreakerBlock>()
        for (ob in orderBlocks) {
            val obHigh = ob.top.toDouble()
            val obLow = ob.bottom.toDouble()
            val sub = candles.filter { it.openTime > ob.timestamp }

            if (ob.direction == FVGDirection.BEARISH) {
                // Bearish OB broken upwards becomes Bullish Breaker (+BRK Support)
                val breakCandle = sub.firstOrNull { it.close > obHigh }
                if (breakCandle != null) {
                    val isMit = sub.any { it.openTime > breakCandle.openTime && it.low < obLow }
                    breakers.add(
                        BreakerBlock(
                            id = "BRK-BULL-${ob.timestamp}",
                            direction = FVGDirection.BULLISH,
                            top = obHigh,
                            bottom = obLow,
                            originTimestamp = ob.timestamp,
                            brokenTimestamp = breakCandle.openTime,
                            isMitigated = isMit
                        )
                    )
                }
            } else {
                // Bullish OB broken downwards becomes Bearish Breaker (-BRK Resistance)
                val breakCandle = sub.firstOrNull { it.close < obLow }
                if (breakCandle != null) {
                    val isMit = sub.any { it.openTime > breakCandle.openTime && it.high > obHigh }
                    breakers.add(
                        BreakerBlock(
                            id = "BRK-BEAR-${ob.timestamp}",
                            direction = FVGDirection.BEARISH,
                            top = obHigh,
                            bottom = obLow,
                            originTimestamp = ob.timestamp,
                            brokenTimestamp = breakCandle.openTime,
                            isMitigated = isMit
                        )
                    )
                }
            }
        }
        return breakers
    }

    private fun findLiquiditySweeps(candles: List<Candle>, swingPoints: List<SwingPoint>): List<LiquiditySweep> {
        val sweeps = mutableListOf<LiquiditySweep>()
        val highs = swingPoints.filter { it.type == SwingType.HIGH }
        val lows = swingPoints.filter { it.type == SwingType.LOW }

        for (i in 1 until candles.size) {
            val c = candles[i]
            // BSL Sweep
            for (sh in highs) {
                if (sh.timestamp < c.openTime) {
                    val lvl = sh.price.toDouble()
                    if (c.high > lvl && c.close < lvl) {
                        sweeps.add(
                            LiquiditySweep(
                                type = "BSL",
                                sweepPrice = c.high,
                                levelPrice = lvl,
                                candleIndex = i,
                                timestamp = c.openTime
                            )
                        )
                    }
                }
            }
            // SSL Sweep
            for (sl in lows) {
                if (sl.timestamp < c.openTime) {
                    val lvl = sl.price.toDouble()
                    if (c.low < lvl && c.close > lvl) {
                        sweeps.add(
                            LiquiditySweep(
                                type = "SSL",
                                sweepPrice = c.low,
                                levelPrice = lvl,
                                candleIndex = i,
                                timestamp = c.openTime
                            )
                        )
                    }
                }
            }
        }
        return sweeps
    }

    private fun generateSetups(
        candles: List<Candle>,
        bias: MarketBias,
        swingPoints: List<SwingPoint>,
        orderBlocks: List<OrderBlock>,
        fvgs: List<FairValueGap>,
        breakers: List<BreakerBlock>,
        sweeps: List<LiquiditySweep>,
        pdZone: PremiumDiscountZone?
    ): List<SmcSetup> {
        val setups = mutableListOf<SmcSetup>()
        if (candles.isEmpty()) return setups
        val lastIdx = candles.size - 1
        val lastCandle = candles[lastIdx]
        val currentPrice = lastCandle.close

        // 1. Demand Order Block Retest (Bullish)
        val activeDemand = orderBlocks.filter { it.direction == FVGDirection.BULLISH && !it.isMitigated }.lastOrNull()
        if (activeDemand != null) {
            val entry = activeDemand.top.toDouble()
            val sl = activeDemand.bottom.toDouble() * 0.995
            val risk = max(0.01, entry - sl)
            val tp1 = entry + risk * 2.0
            val tp2 = entry + risk * 3.5
            setups.add(
                SmcSetup(
                    id = "SETUP-OB-DEMAND",
                    name = "Demand Order Block Retest",
                    strategyType = "ORDER_BLOCK_DEMAND_RETEST",
                    direction = "bullish",
                    entryPrice = round2(entry),
                    stopLoss = round2(sl),
                    target1 = round2(tp1),
                    target2 = round2(tp2),
                    riskReward = 2.5,
                    conviction = 88,
                    candleIndex = lastIdx,
                    formationTime = activeDemand.timestamp,
                    confirmationTime = lastCandle.openTime,
                    explanation = "Institutional demand mitigation retest at active order block zone."
                )
            )
        }

        // 2. Supply Order Block Retest (Bearish)
        val activeSupply = orderBlocks.filter { it.direction == FVGDirection.BEARISH && !it.isMitigated }.lastOrNull()
        if (activeSupply != null) {
            val entry = activeSupply.bottom.toDouble()
            val sl = activeSupply.top.toDouble() * 1.005
            val risk = max(0.01, sl - entry)
            val tp1 = entry - risk * 2.0
            val tp2 = entry - risk * 3.5
            setups.add(
                SmcSetup(
                    id = "SETUP-OB-SUPPLY",
                    name = "Supply Order Block Retest",
                    strategyType = "ORDER_BLOCK_SUPPLY_RETEST",
                    direction = "bearish",
                    entryPrice = round2(entry),
                    stopLoss = round2(sl),
                    target1 = round2(tp1),
                    target2 = round2(tp2),
                    riskReward = 2.5,
                    conviction = 88,
                    candleIndex = lastIdx,
                    formationTime = activeSupply.timestamp,
                    confirmationTime = lastCandle.openTime,
                    explanation = "Institutional supply mitigation retest at active order block zone."
                )
            )
        }

        // 3. FVG Retracement (Bullish)
        val unmitBullFvg = fvgs.filter { it.direction == FVGDirection.BULLISH && !it.isMitigated }.lastOrNull()
        if (unmitBullFvg != null) {
            val entry = unmitBullFvg.cePrice
            val sl = unmitBullFvg.bottom * 0.997
            val risk = max(0.01, entry - sl)
            setups.add(
                SmcSetup(
                    id = "SETUP-FVG-BULL",
                    name = "Bullish FVG Retracement",
                    strategyType = "FVG_BULLISH_RETRACEMENT",
                    direction = "bullish",
                    entryPrice = round2(entry),
                    stopLoss = round2(sl),
                    target1 = round2(entry + risk * 2.0),
                    target2 = round2(entry + risk * 3.2),
                    riskReward = 2.4,
                    conviction = 84,
                    candleIndex = unmitBullFvg.candleIndex,
                    formationTime = unmitBullFvg.timestamp,
                    confirmationTime = lastCandle.openTime,
                    explanation = "Consequent encroachment fill on unmitigated bullish imbalance."
                )
            )
        }

        // 4. FVG Retracement (Bearish)
        val unmitBearFvg = fvgs.filter { it.direction == FVGDirection.BEARISH && !it.isMitigated }.lastOrNull()
        if (unmitBearFvg != null) {
            val entry = unmitBearFvg.cePrice
            val sl = unmitBearFvg.top * 1.003
            val risk = max(0.01, sl - entry)
            setups.add(
                SmcSetup(
                    id = "SETUP-FVG-BEAR",
                    name = "Bearish FVG Retracement",
                    strategyType = "FVG_BEARISH_RETRACEMENT",
                    direction = "bearish",
                    entryPrice = round2(entry),
                    stopLoss = round2(sl),
                    target1 = round2(entry - risk * 2.0),
                    target2 = round2(entry - risk * 3.2),
                    riskReward = 2.4,
                    conviction = 84,
                    candleIndex = unmitBearFvg.candleIndex,
                    formationTime = unmitBearFvg.timestamp,
                    confirmationTime = lastCandle.openTime,
                    explanation = "Consequent encroachment fill on unmitigated bearish imbalance."
                )
            )
        }

        // 5. Breaker Block Retest (+BRK Support / -BRK Resistance)
        val activeBrk = breakers.filter { !it.isMitigated }.lastOrNull()
        if (activeBrk != null) {
            if (activeBrk.direction == FVGDirection.BULLISH) {
                val entry = activeBrk.top
                val sl = activeBrk.bottom * 0.995
                val risk = max(0.01, entry - sl)
                setups.add(
                    SmcSetup(
                        id = "SETUP-BRK-BULL",
                        name = "Bullish Breaker Retest",
                        strategyType = "BREAKER_BLOCK_RETEST",
                        direction = "bullish",
                        entryPrice = round2(entry),
                        stopLoss = round2(sl),
                        target1 = round2(entry + risk * 2.2),
                        target2 = round2(entry + risk * 3.5),
                        riskReward = 2.6,
                        conviction = 82,
                        candleIndex = lastIdx,
                        formationTime = activeBrk.brokenTimestamp,
                        confirmationTime = lastCandle.openTime,
                        explanation = "Failed bearish OB flipped to institutional bullish demand support."
                    )
                )
            } else {
                val entry = activeBrk.bottom
                val sl = activeBrk.top * 1.005
                val risk = max(0.01, sl - entry)
                setups.add(
                    SmcSetup(
                        id = "SETUP-BRK-BEAR",
                        name = "Bearish Breaker Retest",
                        strategyType = "BREAKER_BLOCK_RETEST",
                        direction = "bearish",
                        entryPrice = round2(entry),
                        stopLoss = round2(sl),
                        target1 = round2(entry - risk * 2.2),
                        target2 = round2(entry - risk * 3.5),
                        riskReward = 2.6,
                        conviction = 82,
                        candleIndex = lastIdx,
                        formationTime = activeBrk.brokenTimestamp,
                        confirmationTime = lastCandle.openTime,
                        explanation = "Failed bullish OB flipped to institutional bearish supply resistance."
                    )
                )
            }
        }

        // 6. Liquidity Sweep Reversals (BSL / SSL)
        val lastSweep = sweeps.lastOrNull()
        if (lastSweep != null && (lastIdx - lastSweep.candleIndex) <= 8) {
            if (lastSweep.type == "SSL") {
                val entry = currentPrice
                val sl = lastSweep.sweepPrice * 0.996
                val risk = max(0.01, entry - sl)
                setups.add(
                    SmcSetup(
                        id = "SETUP-SWEEP-SSL",
                        name = "SSL Liquidity Pool Sweep (Bullish)",
                        strategyType = "LIQUIDITY_SWEEP_REVERSAL",
                        direction = "bullish",
                        entryPrice = round2(entry),
                        stopLoss = round2(sl),
                        target1 = round2(entry + risk * 2.0),
                        target2 = round2(entry + risk * 3.4),
                        riskReward = 2.5,
                        conviction = 86,
                        candleIndex = lastSweep.candleIndex,
                        formationTime = lastSweep.timestamp,
                        confirmationTime = lastCandle.openTime,
                        explanation = "Sell-side liquidity purged below swing low with instant institutional reclaim."
                    )
                )
            } else {
                val entry = currentPrice
                val sl = lastSweep.sweepPrice * 1.004
                val risk = max(0.01, sl - entry)
                setups.add(
                    SmcSetup(
                        id = "SETUP-SWEEP-BSL",
                        name = "BSL Liquidity Pool Sweep (Bearish)",
                        strategyType = "LIQUIDITY_SWEEP_REVERSAL",
                        direction = "bearish",
                        entryPrice = round2(entry),
                        stopLoss = round2(sl),
                        target1 = round2(entry - risk * 2.0),
                        target2 = round2(entry - risk * 3.4),
                        riskReward = 2.5,
                        conviction = 86,
                        candleIndex = lastSweep.candleIndex,
                        formationTime = lastSweep.timestamp,
                        confirmationTime = lastCandle.openTime,
                        explanation = "Buy-side liquidity swept above swing high with sharp rejection into range."
                    )
                )
            }
        }

        // 7. Dealing Range OTE (61.8% - 78.6% Optimal Trade Entry)
        if (pdZone != null) {
            val high = pdZone.legHigh.toDouble()
            val low = pdZone.legLow.toDouble()
            val range = high - low
            if (range > 0) {
                if (currentPrice < pdZone.equilibrium.toDouble()) {
                    // Discount Range -> Bullish OTE
                    val oteEntry = low + range * 0.618
                    val sl = low * 0.995
                    val risk = max(0.01, oteEntry - sl)
                    val tp1 = high
                    val tp2 = high + range * 0.272
                    setups.add(
                        SmcSetup(
                            id = "SETUP-OTE-LONG",
                            name = "Discount Dealing Range OTE Long",
                            strategyType = "PREMIUM_DISCOUNT_OTE",
                            direction = "bullish",
                            entryPrice = round2(oteEntry),
                            stopLoss = round2(sl),
                            target1 = round2(tp1),
                            target2 = round2(tp2),
                            riskReward = round2((tp1 - oteEntry) / risk),
                            conviction = 90,
                            candleIndex = lastIdx,
                            formationTime = lastCandle.openTime - 60_000L,
                            confirmationTime = lastCandle.openTime,
                            explanation = "Optimal trade entry at 61.8% deep discount Fibonacci equilibrium retracement."
                        )
                    )
                } else {
                    // Premium Range -> Bearish OTE
                    val oteEntry = high - range * 0.618
                    val sl = high * 1.005
                    val risk = max(0.01, sl - oteEntry)
                    val tp1 = low
                    val tp2 = low - range * 0.272
                    setups.add(
                        SmcSetup(
                            id = "SETUP-OTE-SHORT",
                            name = "Premium Dealing Range OTE Short",
                            strategyType = "PREMIUM_DISCOUNT_OTE",
                            direction = "bearish",
                            entryPrice = round2(oteEntry),
                            stopLoss = round2(sl),
                            target1 = round2(tp1),
                            target2 = round2(tp2),
                            riskReward = round2((oteEntry - tp1) / risk),
                            conviction = 90,
                            candleIndex = lastIdx,
                            formationTime = lastCandle.openTime - 60_000L,
                            confirmationTime = lastCandle.openTime,
                            explanation = "Optimal trade entry at 61.8% premium Fibonacci equilibrium exhaustion zone."
                        )
                    )
                }
            }
        }

        return setups
    }

    private fun round2(v: Double): Double = (v * 100.0).let { Math.round(it) / 100.0 }

    private fun isImpulsiveMove(candles: List<Candle>, obIndex: Int): Boolean {
        if (obIndex >= candles.size - 1 || obIndex <= 0) return false
        val nextCandle = candles[obIndex + 1]
        val bodySize = abs(nextCandle.close - nextCandle.open)
        val lookbackCandles = candles.subList((obIndex - 5).coerceAtLeast(0), obIndex)
        if (lookbackCandles.isEmpty()) return false
        val avgBodySize = lookbackCandles.map { abs(it.close - it.open) }.average()
        return !avgBodySize.isNaN() && bodySize > avgBodySize * 1.5
    }

    private fun findLiquidityZones(swingPoints: List<SwingPoint>): List<LiquidityZone> {
        val zones = mutableListOf<LiquidityZone>()
        val highs = swingPoints.filter { it.type == SwingType.HIGH }
        val lows = swingPoints.filter { it.type == SwingType.LOW }

        for (i in highs.indices) {
            for (j in i + 1 until highs.size) {
                val diff = (highs[i].price - highs[j].price).abs()
                val avg = (highs[i].price + highs[j].price).divide(BigDecimal("2"), mathContext)
                if (avg > BigDecimal.ZERO && diff.divide(avg, mathContext) < liquidityThreshold) {
                    zones.add(LiquidityZone(LiquidityType.EQUAL_HIGHS, highs[i].price, highs[i].timestamp, highs[j].timestamp))
                }
            }
        }

        for (i in lows.indices) {
            for (j in i + 1 until lows.size) {
                val diff = (lows[i].price - lows[j].price).abs()
                val avg = (lows[i].price + lows[j].price).divide(BigDecimal("2"), mathContext)
                if (avg > BigDecimal.ZERO && diff.divide(avg, mathContext) < liquidityThreshold) {
                    zones.add(LiquidityZone(LiquidityType.EQUAL_LOWS, lows[i].price, lows[i].timestamp, lows[j].timestamp))
                }
            }
        }
        return zones
    }

    private fun calculatePDZone(swingPoints: List<SwingPoint>): PremiumDiscountZone? {
        if (swingPoints.size < 2) return null
        val recentHigh = swingPoints.filter { it.type == SwingType.HIGH }.lastOrNull()?.price ?: return null
        val recentLow = swingPoints.filter { it.type == SwingType.LOW }.lastOrNull()?.price ?: return null
        val eq = (recentHigh + recentLow).divide(BigDecimal("2"), mathContext)
        return PremiumDiscountZone(recentHigh, recentLow, eq)
    }

    private fun findLastOpposingCandle(candles: List<Candle>, startIndex: Int, isBullishSearch: Boolean): Candle? {
        for (i in startIndex downTo 1) {
            val c = candles[i]
            val isBullish = c.close > c.open
            if (isBullish == isBullishSearch) return c
        }
        return null
    }
}
