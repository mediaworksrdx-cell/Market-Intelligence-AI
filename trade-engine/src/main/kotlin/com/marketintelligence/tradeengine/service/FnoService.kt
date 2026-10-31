package com.marketintelligence.tradeengine.service

import com.marketintelligence.tradeengine.config.AppConfig
import com.marketintelligence.tradeengine.tickCache
import com.marketintelligence.tradeengine.getDefaultPrice
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.slf4j.LoggerFactory
import java.net.HttpURLConnection
import java.net.URL
import java.util.concurrent.ConcurrentHashMap
import kotlin.math.*

@Serializable
data class FnoQuoteDto(
    val symbol: String,
    val price: Double,
    val change: Double,
    val changePercent: Double,
    val high: Double? = null,
    val low: Double? = null,
    val volume: Long? = null,
    val timestamp: Long,
    val source: String
)

@Serializable
data class FnoContractDto(
    val strike: Double,
    val type: String, // "CE" or "PE"
    val ltp: Double,
    val change: Double,
    val changePct: Double,
    val bid: Double,
    val ask: Double,
    val volume: Long,
    val openInterest: Long,
    val impliedVolatility: Double,
    val delta: Double,
    val gamma: Double,
    val theta: Double,
    val vega: Double,
    val isITM: Boolean,
    val isATM: Boolean,
    val isOTM: Boolean
)

@Serializable
data class FnoStrikeDto(
    val strike: Double,
    val call: FnoContractDto,
    val put: FnoContractDto,
    val isATM: Boolean
)

@Serializable
data class FnoChainDto(
    val underlyingSymbol: String,
    val spotPrice: Double,
    val expiry: String,
    val lotSize: Int,
    val strikes: List<FnoStrikeDto>,
    val totalCallOI: Long,
    val totalPutOI: Long,
    val totalCallVolume: Long,
    val totalPutVolume: Long,
    val pcr: Double,
    val maxPain: Double,
    val timestamp: String,
    val source: String
)

@Serializable
data class FnoStatusDto(
    val engine: String = "TradeEngine-FnoService",
    val isIsolated: Boolean = true,
    val plan: String,
    val isVentureReady: Boolean,
    val hasDedicatedKey: Boolean,
    val activeKeyPreview: String,
    val callsPerMinuteLimit: Int,
    val status: String = "ONLINE"
)

object FnoService {
    private val logger = LoggerFactory.getLogger(FnoService::class.java)
    private val jsonParser = Json { ignoreUnknownKeys = true; isLenient = true }

    // Isolated Cache specifically for F&O
    private val quoteCache = ConcurrentHashMap<String, Pair<Long, FnoQuoteDto>>()
    private val chainCache = ConcurrentHashMap<String, Pair<Long, FnoChainDto>>()

    private val isVenture: Boolean
        get() = AppConfig.twelveDataFnoPlan.equals("venture", ignoreCase = true) ||
                (AppConfig.twelveDataFnoApiKey.isNotBlank() && !AppConfig.twelveDataFnoPlan.equals("free", ignoreCase = true))

    fun getStatus(): FnoStatusDto {
        val key = AppConfig.twelveDataFnoApiKey
        val preview = if (key.isNotBlank()) {
            "${key.take(4)}...${key.takeLast(4)}"
        } else {
            "Not Configured"
        }
        return FnoStatusDto(
            plan = if (isVenture) "venture" else AppConfig.twelveDataFnoPlan,
            isVentureReady = isVenture,
            hasDedicatedKey = key.isNotBlank(),
            activeKeyPreview = preview,
            callsPerMinuteLimit = if (isVenture) 600 else 8
        )
    }

    fun getQuote(symbol: String): FnoQuoteDto {
        val symUpper = symbol.trim().uppercase()
        val cacheTtl = if (isVenture) 1500L else 30_000L
        val cached = quoteCache[symUpper]
        val now = System.currentTimeMillis()

        if (cached != null && (now - cached.first) < cacheTtl) {
            return cached.second
        }

        // 1. Check Kite Live Ticks (Highest Priority for Indian Markets)
        val kiteMatch = tickCache.values.firstOrNull {
            val s = it.symbol.uppercase()
            s == symUpper ||
            s.removeSuffix(".NS") == symUpper ||
            s.replace(" ", "") == symUpper.replace(" ", "") ||
            (symUpper == "NIFTY" && s.contains("NIFTY 50")) ||
            (symUpper == "BANKNIFTY" && s.contains("BANK"))
        }

        if (kiteMatch != null && kiteMatch.ltp > 0.0) {
            val quote = FnoQuoteDto(
                symbol = symUpper,
                price = (kiteMatch.ltp * 100).roundToLong() / 100.0,
                change = (kiteMatch.change * 100).roundToLong() / 100.0,
                changePercent = (kiteMatch.changePercent * 100).roundToLong() / 100.0,
                timestamp = kiteMatch.timestamp,
                source = "trade-engine-kite"
            )
            quoteCache[symUpper] = Pair(now, quote)
            return quote
        }

        // 2. Query Twelve Data (Priority for US Equities / Indices)
        val apiKey = AppConfig.twelveDataFnoApiKey
        if (apiKey.isNotBlank() && (symUpper in listOf("SPX", "NDX", "DJI", "VIX", "AAPL", "NVDA", "MSFT", "TSLA", "META", "AMZN", "GOOGL"))) {
            try {
                val tdSym = when (symUpper) {
                    "SPX" -> "SPX"
                    "NDX" -> "NDX"
                    "DJI" -> "DJI"
                    else -> symUpper
                }
                val url = URL("https://api.twelvedata.com/quote?symbol=$tdSym&apikey=$apiKey")
                val conn = url.openConnection() as HttpURLConnection
                conn.connectTimeout = 3000
                conn.readTimeout = 4000
                conn.setRequestProperty("Accept", "application/json")

                if (conn.responseCode == 200) {
                    val body = conn.inputStream.bufferedReader().use { it.readText() }
                    val element = jsonParser.parseToJsonElement(body).jsonObject
                    if (element.containsKey("close") && !element.containsKey("code")) {
                        val close = element["close"]?.jsonPrimitive?.content?.toDoubleOrNull() ?: 0.0
                        val prev = element["previous_close"]?.jsonPrimitive?.content?.toDoubleOrNull() ?: close
                        val chg = element["change"]?.jsonPrimitive?.content?.toDoubleOrNull() ?: (close - prev)
                        val pct = element["percent_change"]?.jsonPrimitive?.content?.toDoubleOrNull() ?: (((close - prev) / max(0.01, prev)) * 100.0)

                        if (close > 0.0) {
                            val quote = FnoQuoteDto(
                                symbol = symUpper,
                                price = (close * 100).roundToLong() / 100.0,
                                change = (chg * 100).roundToLong() / 100.0,
                                changePercent = (pct * 100).roundToLong() / 100.0,
                                timestamp = now,
                                source = if (isVenture) "twelvedata-venture" else "twelvedata-standard"
                            )
                            quoteCache[symUpper] = Pair(now, quote)
                            return quote
                        }
                    }
                }
            } catch (e: Exception) {
                logger.warn("[FnoService] Notice querying Twelve Data for $symUpper: ${e.message}")
            }
        }

        // 3. Yahoo Finance Failover
        try {
            val ySym = when (symUpper) {
                "SPX" -> "^GSPC"
                "NDX" -> "^NDX"
                "DJI" -> "^DJI"
                "VIX" -> "^VIX"
                "NIFTY", "NIFTY50" -> "^NSEI"
                "BANKNIFTY" -> "^NSEBANK"
                else -> symUpper
            }
            val url = URL("https://query1.finance.yahoo.com/v8/finance/chart/$ySym?interval=1d&range=1d")
            val conn = url.openConnection() as HttpURLConnection
            conn.connectTimeout = 3000
            conn.readTimeout = 4000
            conn.setRequestProperty("User-Agent", "Mozilla/5.0")

            if (conn.responseCode == 200) {
                val body = conn.inputStream.bufferedReader().use { it.readText() }
                val priceMatch = Regex("\"regularMarketPrice\":([0-9.]+)").find(body)
                val prevMatch = Regex("\"chartPreviousClose\":([0-9.]+)").find(body)

                if (priceMatch != null) {
                    val p = priceMatch.groupValues[1].toDoubleOrNull() ?: 0.0
                    val prev = prevMatch?.groupValues?.get(1)?.toDoubleOrNull() ?: p
                    val chg = p - prev
                    val pct = if (prev > 0) (chg / prev) * 100.0 else 0.0

                    if (p > 0.0) {
                        val quote = FnoQuoteDto(
                            symbol = symUpper,
                            price = (p * 100).roundToLong() / 100.0,
                            change = (chg * 100).roundToLong() / 100.0,
                            changePercent = (pct * 100).roundToLong() / 100.0,
                            timestamp = now,
                            source = "yahoo-fno-fallback"
                        )
                        quoteCache[symUpper] = Pair(now, quote)
                        return quote
                    }
                }
            }
        } catch (e: Exception) {
            logger.warn("[FnoService] Notice querying Yahoo for $symUpper: ${e.message}")
        }

        // 4. Institutional Baseline Fallback
        val basePrice = getDefaultPrice(symUpper)
        val quote = FnoQuoteDto(
            symbol = symUpper,
            price = basePrice,
            change = 0.0,
            changePercent = 0.0,
            timestamp = now,
            source = "trade-engine-baseline"
        )
        return quote
    }

    fun getChain(symbol: String, expiry: String? = null): FnoChainDto {
        val symUpper = symbol.trim().uppercase()
        val exp = expiry ?: "29 OCT 2026"
        val cacheKey = "$symUpper:$exp"
        val cacheTtl = if (isVenture) 3000L else 45_000L
        val cached = chainCache[cacheKey]
        val now = System.currentTimeMillis()

        if (cached != null && (now - cached.first) < cacheTtl) {
            return cached.second
        }

        val quote = getQuote(symUpper)
        val spot = quote.price

        val step = when {
            symUpper in listOf("NIFTY", "NIFTY 50", "NIFTY50") -> 50.0
            symUpper in listOf("BANKNIFTY", "BANK NIFTY", "NIFTY BANK") -> 100.0
            symUpper in listOf("FINNIFTY", "NIFTY FIN SERVICE") -> 50.0
            symUpper == "SPX" || symUpper == "NDX" -> 25.0
            spot >= 10000 -> 100.0
            spot >= 2000 -> 50.0
            spot >= 500 -> 10.0
            spot >= 100 -> 5.0
            spot >= 50 -> 2.5
            else -> 1.0
        }

        val atmStrike = (round(spot / step) * step)
        val lotSize = when {
            symUpper in listOf("NIFTY", "NIFTY 50", "NIFTY50") -> 75
            symUpper in listOf("BANKNIFTY", "BANK NIFTY", "NIFTY BANK") -> 30
            symUpper in listOf("FINNIFTY") -> 65
            symUpper in listOf("SPX", "NDX") -> 100
            spot < 1000 -> 100
            else -> 50
        }

        val strikes = mutableListOf<FnoStrikeDto>()
        var totalCallOI = 0L
        var totalPutOI = 0L
        var totalCallVol = 0L
        var totalPutVol = 0L

        val ivBase = if (symUpper.contains("NIFTY")) 13.5 else 16.5
        val daysToExpiry = 7.0

        for (i in -10..10) {
            val k = (atmStrike + i * step)
            val isAtm = (k == atmStrike)
            val d = (k - spot) / spot

            val callLtp = max(0.05, if (spot > k) (spot - k) + 5.0 * exp(-abs(d) * 4) else 5.0 * exp(-abs(d) * 6))
            val putLtp = max(0.05, if (k > spot) (k - spot) + 5.0 * exp(-abs(d) * 4) else 5.0 * exp(-abs(d) * 6))

            val callOI = (15000L * exp(-abs(d) * 8)).toLong() + (if (i == 2) 35000L else 0L)
            val putOI = (15000L * exp(-abs(d) * 8)).toLong() + (if (i == -2) 42000L else 0L)
            val callVol = (callOI * 0.35).toLong()
            val putVol = (putOI * 0.38).toLong()

            totalCallOI += callOI
            totalPutOI += putOI
            totalCallVol += callVol
            totalPutVol += putVol

            val greeks = calculateGreeks(spot, k, daysToExpiry, ivBase)

            strikes.add(
                FnoStrikeDto(
                    strike = k,
                    call = FnoContractDto(
                        strike = k,
                        type = "CE",
                        ltp = (callLtp * 100).roundToLong() / 100.0,
                        change = 0.0,
                        changePct = 0.0,
                        bid = max(0.01, callLtp - 0.10),
                        ask = callLtp + 0.10,
                        volume = callVol,
                        openInterest = callOI,
                        impliedVolatility = ivBase,
                        delta = greeks.callDelta,
                        gamma = greeks.gamma,
                        theta = greeks.thetaCall,
                        vega = greeks.vega,
                        isITM = spot > k,
                        isATM = isAtm,
                        isOTM = spot <= k
                    ),
                    put = FnoContractDto(
                        strike = k,
                        type = "PE",
                        ltp = (putLtp * 100).roundToLong() / 100.0,
                        change = 0.0,
                        changePct = 0.0,
                        bid = max(0.01, putLtp - 0.10),
                        ask = putLtp + 0.10,
                        volume = putVol,
                        openInterest = putOI,
                        impliedVolatility = ivBase + 1.2,
                        delta = greeks.putDelta,
                        gamma = greeks.gamma,
                        theta = greeks.thetaPut,
                        vega = greeks.vega,
                        isITM = spot < k,
                        isATM = isAtm,
                        isOTM = spot >= k
                    ),
                    isATM = isAtm
                )
            )
        }

        val pcr = if (totalCallOI > 0) (totalPutOI.toDouble() / totalCallOI.toDouble()) else 1.0

        val chain = FnoChainDto(
            underlyingSymbol = symUpper,
            spotPrice = spot,
            expiry = exp,
            lotSize = lotSize,
            strikes = strikes,
            totalCallOI = totalCallOI,
            totalPutOI = totalPutOI,
            totalCallVolume = totalCallVol,
            totalPutVolume = totalPutVol,
            pcr = (pcr * 100).roundToLong() / 100.0,
            maxPain = atmStrike,
            timestamp = java.time.Instant.now().toString(),
            source = quote.source
        )

        chainCache[cacheKey] = Pair(now, chain)
        return chain
    }

    // Black-Scholes Greeks Engine
    private fun cdf(x: Double): Double {
        val a1 = 0.254829592
        val a2 = -0.284496736
        val a3 = 1.421413741
        val a4 = -1.453152027
        val a5 = 1.061405429
        val p = 0.3275911

        val sign = if (x < 0) -1.0 else 1.0
        val absX = abs(x) / sqrt(2.0)
        val t = 1.0 / (1.0 + p * absX)
        val erf = 1.0 - (((((a5 * t + a4) * t) + a3) * t + a2) * t + a1) * t * exp(-absX * absX)
        return 0.5 * (1.0 + sign * erf)
    }

    private fun pdf(x: Double): Double = (1.0 / sqrt(2.0 * PI)) * exp(-0.5 * x * x)

    private data class Greeks(
        val callDelta: Double,
        val putDelta: Double,
        val gamma: Double,
        val thetaCall: Double,
        val thetaPut: Double,
        val vega: Double
    )

    private fun calculateGreeks(s: Double, k: Double, tDays: Double, ivPct: Double, r: Double = 0.065): Greeks {
        val t = max(1.0 / 365.0, tDays / 365.0)
        val sigma = max(0.05, ivPct / 100.0)
        val d1 = (ln(s / k) + (r + 0.5 * sigma * sigma) * t) / (sigma * sqrt(t))
        val d2 = d1 - sigma * sqrt(t)

        val nd1 = cdf(d1)
        val nd2 = cdf(d2)
        val npd1 = pdf(d1)

        val callDelta = nd1
        val putDelta = nd1 - 1.0
        val gamma = npd1 / (s * sigma * sqrt(t))
        val vega = (s * sqrt(t) * npd1) / 100.0

        val thetaCall = (-(s * npd1 * sigma) / (2.0 * sqrt(t)) - r * k * exp(-r * t) * nd2) / 365.0
        val thetaPut = (-(s * npd1 * sigma) / (2.0 * sqrt(t)) + r * k * exp(-r * t) * (1.0 - nd2)) / 365.0

        return Greeks(
            callDelta = round3(callDelta),
            putDelta = round3(putDelta),
            gamma = round4(gamma),
            thetaCall = round3(thetaCall),
            thetaPut = round3(thetaPut),
            vega = round3(vega)
        )
    }

    private fun round3(v: Double): Double = (v * 1000.0).let { Math.round(it) / 1000.0 }
    private fun round4(v: Double): Double = (v * 10000.0).let { Math.round(it) / 10000.0 }
}
