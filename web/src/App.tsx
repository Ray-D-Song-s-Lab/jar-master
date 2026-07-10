import { Button } from 'antd'
import { useState } from 'react'

function App() {
  const [count, setCount] = useState(0)

  return (
    <>
      <h1 className='text-red-300'>{count}</h1>
      <Button onClick={() => setCount(prev => prev + 1)} type='primary'>add</Button>
    </>
  )
}

export default App
