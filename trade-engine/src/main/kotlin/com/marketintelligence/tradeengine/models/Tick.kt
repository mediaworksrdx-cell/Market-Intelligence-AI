package com.marketintelligence.tradeengine.models

import kotlinx.serialization.Serializable

@Serializable
data class Tick(
    val symbol: String,
    val price: Double,
    val volume: Double,
    val timestamp: Long,
    val change: Double? = 0.0,
    val changePercent: Double? = 0.0
)
