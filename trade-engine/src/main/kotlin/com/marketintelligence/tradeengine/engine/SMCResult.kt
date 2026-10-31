package com.marketintelligence.tradeengine.engine

import kotlinx.serialization.Serializable
import com.marketintelligence.tradeengine.util.BigDecimalSerializer
import java.math.BigDecimal

@Serializable
data class FVGResult(
    val direction: FVGDirection,
    @Serializable(with = BigDecimalSerializer::class) val top: BigDecimal,
    @Serializable(with = BigDecimalSerializer::class) val bottom: BigDecimal,
    val strength: Double,
    val isMitigated: Boolean,
    val startTimestamp: Long,
    val endTimestamp: Long,
    val explanation: ExplanationComponent
)

@Serializable
data class FairValueGap(
    val id: String,
    val direction: FVGDirection,
    val top: Double,
    val bottom: Double,
    val cePrice: Double,
    val candleIndex: Int,
    val timestamp: Long,
    val isMitigated: Boolean,
    val isInverse: Boolean = false
)

@Serializable
data class BreakerBlock(
    val id: String,
    val direction: FVGDirection,
    val top: Double,
    val bottom: Double,
    val originTimestamp: Long,
    val brokenTimestamp: Long,
    val isMitigated: Boolean = false
)

@Serializable
data class LiquiditySweep(
    val type: String,
    val sweepPrice: Double,
    val levelPrice: Double,
    val candleIndex: Int,
    val timestamp: Long
)

@Serializable
data class SmcSetup(
    val id: String,
    val name: String,
    val strategyType: String,
    val direction: String,
    val entryPrice: Double,
    val stopLoss: Double,
    val target1: Double,
    val target2: Double,
    val riskReward: Double,
    val conviction: Int,
    val candleIndex: Int,
    val formationTime: Long,
    val confirmationTime: Long,
    val isMitigated: Boolean = false,
    val explanation: String
)

@Serializable
data class SMCAnalysisResult(
    val bias: MarketBias,
    val swingPoints: List<SwingPoint>,
    val structureEvents: List<MarketStructureEvent>,
    val orderBlocks: List<OrderBlock>,
    val liquidityZones: List<LiquidityZone>,
    val premiumDiscountZone: PremiumDiscountZone?,
    val explanation: ExplanationComponent,
    val fairValueGaps: List<FairValueGap> = emptyList(),
    val breakerBlocks: List<BreakerBlock> = emptyList(),
    val liquiditySweeps: List<LiquiditySweep> = emptyList(),
    val setups: List<SmcSetup> = emptyList()
)

@Serializable
enum class MarketBias {
    BULLISH, BEARISH, RANGING
}

@Serializable
data class SwingPoint(
    val type: SwingType,
    @Serializable(with = BigDecimalSerializer::class) val price: BigDecimal,
    val timestamp: Long
)

@Serializable
enum class SwingType { HIGH, LOW }

@Serializable
data class MarketStructureEvent(
    val type: EventType,
    val timestamp: Long,
    @Serializable(with = BigDecimalSerializer::class) val price: BigDecimal,
    val brokenSwingPointTimestamp: Long
)

@Serializable
enum class EventType { BOS, CHoCH }

@Serializable
data class OrderBlock(
    val direction: FVGDirection,
    @Serializable(with = BigDecimalSerializer::class) val top: BigDecimal,
    @Serializable(with = BigDecimalSerializer::class) val bottom: BigDecimal,
    val timestamp: Long,
    var isMitigated: Boolean = false
)

@Serializable
data class LiquidityZone(
    val type: LiquidityType,
    @Serializable(with = BigDecimalSerializer::class) val priceLevel: BigDecimal,
    val startTimestamp: Long,
    val endTimestamp: Long
)

@Serializable
enum class LiquidityType { EQUAL_HIGHS, EQUAL_LOWS }

@Serializable
data class PremiumDiscountZone(
    @Serializable(with = BigDecimalSerializer::class) val legHigh: BigDecimal,
    @Serializable(with = BigDecimalSerializer::class) val legLow: BigDecimal,
    @Serializable(with = BigDecimalSerializer::class) val equilibrium: BigDecimal
)

@Serializable
enum class FVGDirection { BULLISH, BEARISH }
