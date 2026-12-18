package com.zolo.music.playback

import androidx.media3.common.C
import androidx.media3.common.util.UnstableApi
import androidx.media3.exoplayer.source.ShuffleOrder
import kotlin.random.Random

/**
 * Orden aleatorio de la cola con la pista inicial siempre en primera posición.
 *
 * Media3 genera su propio orden aleatorio al insertar las pistas y no garantiza que la pista
 * desde la que se empieza quede primero; este orden sí lo hace, de modo que la cola mostrada
 * arranca en la pista actual y no aparecen pistas "ya reproducidas" encima.
 */
@UnstableApi
class ZoloShuffleOrder private constructor(
    private val shuffled: IntArray,
) : ShuffleOrder {

    private val indexInShuffled = IntArray(shuffled.size).also { positions ->
        shuffled.forEachIndexed { position, index -> positions[index] = position }
    }

    override fun getLength(): Int = shuffled.size

    override fun getNextIndex(index: Int): Int {
        val position = indexInShuffled[index]
        return if (position + 1 < shuffled.size) shuffled[position + 1] else C.INDEX_UNSET
    }

    override fun getPreviousIndex(index: Int): Int {
        val position = indexInShuffled[index]
        return if (position > 0) shuffled[position - 1] else C.INDEX_UNSET
    }

    override fun getLastIndex(): Int =
        if (shuffled.isNotEmpty()) shuffled.last() else C.INDEX_UNSET

    override fun getFirstIndex(): Int =
        if (shuffled.isNotEmpty()) shuffled.first() else C.INDEX_UNSET

    override fun cloneAndInsert(insertionIndex: Int, insertionCount: Int): ShuffleOrder {
        if (insertionCount <= 0) return this
        val insertionPoints = IntArray(insertionCount)
        val insertionValues = IntArray(insertionCount)
        for (i in 0 until insertionCount) {
            insertionPoints[i] = Random.nextInt(shuffled.size + 1)
            val swapIndex = Random.nextInt(i + 1)
            insertionValues[i] = insertionValues[swapIndex]
            insertionValues[swapIndex] = i + shuffled.size
        }
        val newShuffled = IntArray(shuffled.size + insertionCount)
        var indexInOldShuffled = 0
        var indexInInsertionList = 0
        for (i in newShuffled.indices) {
            if (indexInInsertionList < insertionCount && insertionPoints[indexInInsertionList] == i) {
                newShuffled[i] = insertionValues[indexInInsertionList]
                indexInInsertionList++
            } else {
                newShuffled[i] = shuffled[indexInOldShuffled]
                indexInOldShuffled++
            }
        }
        return ZoloShuffleOrder(newShuffled)
    }

    override fun cloneAndRemove(indexFrom: Int, indexToExclusive: Int): ShuffleOrder {
        val numberOfElementsToRemove = indexToExclusive - indexFrom
        if (numberOfElementsToRemove <= 0) return this
        val newShuffled = IntArray(shuffled.size - numberOfElementsToRemove)
        var foundElementsCount = 0
        for (i in shuffled.indices) {
            val index = shuffled[i]
            if (index >= indexFrom && index < indexToExclusive) {
                foundElementsCount++
            } else {
                val newIndex = if (index >= indexToExclusive) {
                    index - numberOfElementsToRemove
                } else {
                    index
                }
                newShuffled[i - foundElementsCount] = newIndex
            }
        }
        return ZoloShuffleOrder(newShuffled)
    }

    override fun cloneAndClear(): ShuffleOrder = ZoloShuffleOrder(IntArray(0))

    companion object {
        /**
         * Permutación aleatoria de `0 until size` con [first] siempre en la primera posición.
         */
        fun orderFor(size: Int, first: Int): IntArray {
            if (size <= 0) return IntArray(0)
            val start = first.coerceIn(0, size - 1)
            val rest = ArrayList<Int>(size - 1)
            for (index in 0 until size) {
                if (index != start) rest += index
            }
            rest.shuffle()
            return IntArray(size).also { order ->
                order[0] = start
                rest.forEachIndexed { i, index -> order[i + 1] = index }
            }
        }

        /** Indica si [order] es una permutación válida de `0 until size`. */
        fun isPermutation(order: IntArray, size: Int): Boolean {
            if (order.size != size) return false
            val seen = BooleanArray(size)
            for (value in order) {
                if (value < 0 || value >= size || seen[value]) return false
                seen[value] = true
            }
            return true
        }

        fun fromOrder(order: IntArray): ZoloShuffleOrder = ZoloShuffleOrder(order)
    }
}
